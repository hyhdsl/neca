// 本文件定义 neca 与 necat 共用的启动握手帧；帧只用于来源确认，不承载秘密。
package tuihandshake

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	// ProtocolVersion 是当前启动握手协议版本。
	ProtocolVersion uint16 = 1
	// FrameSize 是固定握手帧长度。
	FrameSize = 48
)

var frameMagic = [8]byte{'N', 'E', 'C', 'A', 'T', 'U', 'I', '1'}

// Frame 是一次启动握手帧。
type Frame struct {
	Version uint16
	Nonce   [32]byte
}

// NewFrame 生成带随机 nonce 的当前版本帧。
func NewFrame() (Frame, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return Frame{}, fmt.Errorf("生成握手 nonce: %w", err)
	}
	return Frame{Version: ProtocolVersion, Nonce: nonce}, nil
}

// Encode 将帧编码为固定长度字节。
func (f Frame) Encode() []byte {
	out := make([]byte, FrameSize)
	copy(out[0:8], frameMagic[:])
	binary.BigEndian.PutUint16(out[8:10], f.Version)
	copy(out[10:42], f.Nonce[:])
	return out
}

// Decode 校验 magic、版本、保留位与非零长度。
func Decode(raw []byte) (Frame, error) {
	if len(raw) != FrameSize {
		return Frame{}, fmt.Errorf("握手帧长度 %d，期望 %d", len(raw), FrameSize)
	}
	if !bytes.Equal(raw[0:8], frameMagic[:]) {
		return Frame{}, errors.New("握手帧 magic 不匹配")
	}
	version := binary.BigEndian.Uint16(raw[8:10])
	if version != ProtocolVersion {
		return Frame{}, fmt.Errorf("握手协议版本 %d，期望 %d", version, ProtocolVersion)
	}
	for _, b := range raw[42:48] {
		if b != 0 {
			return Frame{}, errors.New("握手帧保留位非零")
		}
	}
	var f Frame
	f.Version = version
	copy(f.Nonce[:], raw[10:42])
	return f, nil
}

// ReadFrame 从 r 读取一个完整帧。
func ReadFrame(r io.Reader) (Frame, error) {
	raw := make([]byte, FrameSize)
	if _, err := io.ReadFull(r, raw); err != nil {
		return Frame{}, fmt.Errorf("读取握手帧: %w", err)
	}
	return Decode(raw)
}

// WriteFrame 向 w 写入一个完整帧。
func WriteFrame(w io.Writer, f Frame) error {
	_, err := w.Write(f.Encode())
	return err
}
