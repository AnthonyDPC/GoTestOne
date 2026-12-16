package main

// Áudio de uma chamada: o microfone do PC vai para quem ligou, a voz de quem ligou
// sai nos alto-falantes, e os dois lados são gravados num WAV estéreo
// (canal esquerdo = quem ligou, canal direito = você).
//
// Microfone e alto-falante usam o parec/pacat do PulseAudio (no PipeWire também
// funcionam), então não é preciso CGO nem dependência nova no Go.

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/purpshell/meowcaller"
)

// Atraso máximo guardado de cada lado antes de descartar o áudio mais antigo.
// Evita que um lado vá ficando cada vez mais atrasado em relação ao outro.
const maxAtrasoAmostras = 8 * meowcaller.FrameSamples // 480 ms

// conversa liga uma chamada ao microfone, aos alto-falantes e à gravação.
// Ela é ao mesmo tempo a fonte de áudio da chamada (o que você fala) e o destino
// do áudio de quem ligou: passe-a para call.Play e para call.Receive.
type conversa struct {
	gravacao *gravacaoEstereo

	mic        *exec.Cmd
	quadrosMic chan []float32

	mu             sync.Mutex
	falante        *exec.Cmd
	entradaFalante io.WriteCloser

	encerrando atomic.Bool
	fechar     sync.Once
	errFechar  error
}

func novaConversa(arquivo string) (*conversa, error) {
	g, err := novaGravacaoEstereo(arquivo)
	if err != nil {
		return nil, err
	}
	c := &conversa{gravacao: g}
	if err := c.abrirMicrofone(); err != nil {
		fmt.Println("Aviso: microfone indisponível, quem ligar não vai ouvir você:", err)
	}
	if err := c.abrirAltoFalante(); err != nil {
		fmt.Println("Aviso: alto-falante indisponível, você não vai ouvir quem ligou:", err)
	}
	return c, nil
}

// comandoPulse monta um parec/pacat no formato do meowcaller (16 kHz, mono, s16le).
// Ele roda em outro grupo de processos para não receber o Ctrl+C do terminal:
// quem encerra é o próprio programa, depois de desligar as chamadas.
func comandoPulse(nome string) *exec.Cmd {
	cmd := exec.Command(nome, "--raw", "--format=s16le", "--channels=1",
		"--rate="+strconv.Itoa(meowcaller.SampleRate), "--latency-msec=60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stderr = os.Stderr
	return cmd
}

func (c *conversa) abrirMicrofone() error {
	cmd := comandoPulse("parec")
	saida, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.mic = cmd
	// Poucos quadros de folga: se a chamada ainda não está pedindo áudio, os mais
	// antigos são descartados, para a sua voz não chegar atrasada.
	c.quadrosMic = make(chan []float32, 3)

	go func() {
		defer close(c.quadrosMic)
		buf := make([]byte, meowcaller.FrameSamples*2)
		for {
			if _, err := io.ReadFull(saida, buf); err != nil {
				if !c.encerrando.Load() {
					fmt.Println("Aviso: o microfone parou:", err)
				}
				cmd.Wait()
				return
			}
			enviarDescartandoAntigo(c.quadrosMic, deS16(buf))
		}
	}()
	return nil
}

// enviarDescartandoAntigo põe o quadro no canal; se ele estiver cheio, joga fora o mais antigo.
func enviarDescartandoAntigo(ch chan []float32, quadro []float32) {
	for {
		select {
		case ch <- quadro:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}

func (c *conversa) abrirAltoFalante() error {
	cmd := comandoPulse("pacat")
	entrada, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.falante, c.entradaFalante = cmd, entrada
	return nil
}

// ReadFrame entrega à chamada o próximo quadro do microfone. O meowcaller chama isso
// a cada 60 ms; sem quadro pronto ele envia silêncio, então nunca bloqueia aqui.
func (c *conversa) ReadFrame() ([]float32, error) {
	select {
	case quadro, ok := <-c.quadrosMic: // canal nil (sem microfone) nunca fica pronto
		if !ok {
			return nil, io.EOF
		}
		c.gravacao.voce.colocar(quadro)
		return quadro, nil
	default:
		return nil, nil
	}
}

// WriteFrame recebe a voz de quem ligou: grava e toca nos alto-falantes.
func (c *conversa) WriteFrame(quadro []float32) error {
	c.gravacao.quemLigou.colocar(quadro)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entradaFalante != nil {
		if _, err := c.entradaFalante.Write(paraS16(quadro)); err != nil {
			fmt.Println("Aviso: o alto-falante parou:", err)
			c.pararAltoFalante()
		}
	}
	return nil
}

// Close encerra microfone e alto-falante e finaliza o WAV. O meowcaller chama isso
// sozinho quando a chamada termina (como fonte e como destino); só a primeira vez conta.
func (c *conversa) Close() error {
	c.fechar.Do(func() {
		c.encerrando.Store(true)
		if c.mic != nil {
			c.mic.Process.Kill() // a goroutine de leitura recebe EOF e faz o Wait
		}
		c.mu.Lock()
		c.pararAltoFalante()
		c.mu.Unlock()
		c.errFechar = c.gravacao.Close()
	})
	return c.errFechar
}

// pararAltoFalante deve ser chamada com c.mu travado.
func (c *conversa) pararAltoFalante() {
	if c.falante == nil {
		return
	}
	c.falante.Process.Kill()
	c.falante.Wait()
	c.falante, c.entradaFalante = nil, nil
}

// fila guarda as amostras de um lado da conversa até a gravação consumi-las.
type fila struct {
	mu       sync.Mutex
	amostras []float32
}

func (f *fila) colocar(quadro []float32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.amostras = append(f.amostras, quadro...)
	if excesso := len(f.amostras) - maxAtrasoAmostras; excesso > 0 {
		f.amostras = f.amostras[excesso:]
	}
}

// tirar preenche dst com as próximas amostras (silêncio no que faltar) e diz se havia alguma.
func (f *fila) tirar(dst []float32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := copy(dst, f.amostras)
	clear(dst[n:])
	f.amostras = f.amostras[n:]
	return n > 0
}

// gravacaoEstereo escreve um WAV 16 kHz, 16 bits, estéreo: esquerdo = quem ligou,
// direito = você. Um relógio de 60 ms pega um quadro de cada lado por vez, para os
// dois canais ficarem alinhados no tempo mesmo com o áudio da rede chegando irregular.
type gravacaoEstereo struct {
	quemLigou, voce fila

	f       *os.File
	w       *bufio.Writer
	dataLen uint32
	err     error

	parar chan struct{}
	feito chan struct{}
}

func novaGravacaoEstereo(arquivo string) (*gravacaoEstereo, error) {
	f, err := os.Create(arquivo)
	if err != nil {
		return nil, err
	}
	g := &gravacaoEstereo{f: f, w: bufio.NewWriter(f), parar: make(chan struct{}), feito: make(chan struct{})}
	cab := cabecalhoWAV(0) // tamanhos corrigidos no Close
	if _, err := g.w.Write(cab[:]); err != nil {
		f.Close()
		return nil, err
	}
	go g.loop()
	return g, nil
}

func (g *gravacaoEstereo) loop() {
	defer close(g.feito)
	esq := make([]float32, meowcaller.FrameSamples)
	dir := make([]float32, meowcaller.FrameSamples)
	buf := make([]byte, meowcaller.FrameSamples*4)
	// escrever grava um quadro estéreo. Sem áudio em nenhum lado, só grava silêncio se
	// a conversa já começou e não está no fim (para não sobrar silêncio nas pontas).
	escrever := func(fim bool) bool {
		temEsq, temDir := g.quemLigou.tirar(esq), g.voce.tirar(dir)
		if !temEsq && !temDir && (g.dataLen == 0 || fim) {
			return false
		}
		for i := range esq {
			binary.LittleEndian.PutUint16(buf[4*i:], amostraS16(esq[i]))
			binary.LittleEndian.PutUint16(buf[4*i+2:], amostraS16(dir[i]))
		}
		if _, err := g.w.Write(buf); err != nil {
			g.err = err
			return false
		}
		g.dataLen += uint32(len(buf))
		return true
	}

	relogio := time.NewTicker(time.Duration(meowcaller.FrameSamples) * time.Second / meowcaller.SampleRate)
	defer relogio.Stop()
	for g.err == nil {
		select {
		case <-relogio.C:
			escrever(false)
		case <-g.parar:
			for escrever(true) { // grava o que ainda estava na fila
			}
			return
		}
	}
}

func (g *gravacaoEstereo) Close() error {
	close(g.parar)
	<-g.feito
	err := g.err
	if e := g.w.Flush(); err == nil {
		err = e
	}
	cab := cabecalhoWAV(g.dataLen)
	if _, e := g.f.WriteAt(cab[:], 0); err == nil {
		err = e
	}
	if e := g.f.Close(); err == nil {
		err = e
	}
	return err
}

func cabecalhoWAV(dataLen uint32) [44]byte {
	const canais, bytesPorAmostra = 2, 2
	var h [44]byte
	copy(h[0:4], "RIFF")
	binary.LittleEndian.PutUint32(h[4:8], 36+dataLen)
	copy(h[8:12], "WAVE")
	copy(h[12:16], "fmt ")
	binary.LittleEndian.PutUint32(h[16:20], 16) // tamanho do bloco fmt (PCM)
	binary.LittleEndian.PutUint16(h[20:22], 1)  // PCM
	binary.LittleEndian.PutUint16(h[22:24], canais)
	binary.LittleEndian.PutUint32(h[24:28], meowcaller.SampleRate)
	binary.LittleEndian.PutUint32(h[28:32], meowcaller.SampleRate*canais*bytesPorAmostra)
	binary.LittleEndian.PutUint16(h[32:34], canais*bytesPorAmostra)
	binary.LittleEndian.PutUint16(h[34:36], 8*bytesPorAmostra)
	copy(h[36:40], "data")
	binary.LittleEndian.PutUint32(h[40:44], dataLen)
	return h
}

func amostraS16(s float32) uint16 {
	v := s * 32768
	if v > 32767 {
		v = 32767
	} else if v < -32768 {
		v = -32768
	}
	return uint16(int16(v))
}

func paraS16(quadro []float32) []byte {
	b := make([]byte, len(quadro)*2)
	for i, s := range quadro {
		binary.LittleEndian.PutUint16(b[2*i:], amostraS16(s))
	}
	return b
}

func deS16(b []byte) []float32 {
	quadro := make([]float32, len(b)/2)
	for i := range quadro {
		quadro[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	return quadro
}
