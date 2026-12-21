package kwal

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
)

type Codec interface {
	decode(file *os.File, offset int64) (record, int64, error)
	initFile(file *os.File) error
	firstOffset() int64
}

//A record is key, operation, vOffset, vSize

type BinaryCodec struct{}

const (
	magic         string = "KLOGBNRYFILEV001" //MUST HAVE LENGTH 16! (not a factorial)
	recHeaderSize        = 12
	checkStart           = 0
	flagStart            = 4
	opStart              = 5
	keySStart            = 6
	valSStart            = 8
)

func (b BinaryCodec) firstOffset() int64 {
	return 16
}

func (b BinaryCodec) initFile(file *os.File) error {
	_, err := file.Write([]byte("KLOGBNRYFILEV001"))
	return err
}

func (b BinaryCodec) decode(file *os.File, offset int64) (record, int64, error) {
	buf := make([]byte, recHeaderSize)
	_, err := file.ReadAt(buf, offset)
	if err != nil {
		return record{}, 0, err
	}

	checkSum := binary.LittleEndian.Uint32(buf[0:4])
	op := operation(buf[opStart])
	keySize := binary.LittleEndian.Uint16(buf[keySStart:valSStart])
	valSize := binary.LittleEndian.Uint32(buf[valSStart:recHeaderSize])
	keyOffset := offset + recHeaderSize
	valOffset := keyOffset + int64(keySize)

	val := make([]byte, valSize)
	_, err = file.ReadAt(val, valOffset)
	if err != nil {
		return record{}, 0, err
	}
	if checkSum != crc32.ChecksumIEEE(val) {
		return record{}, 0, errors.New("checksum error")
	}

	key := make([]byte, keySize)
	_, err = file.ReadAt(key, keyOffset)
	if err != nil {
		return record{}, 0, err
	}

	next := valOffset + int64(valSize)
	return record{
		key:       string(key),
		operation: op,
		vOffset:   valOffset,
		vSize:     valSize}, next, nil
}

type HtmlCodec struct{}

func (h HtmlCodec) firstOffset() int64 {
	//TODO implement me
	panic("implement me")
}

func (h HtmlCodec) initFile(file *os.File) error {
	//TODO implement me
	panic("implement me")
	return nil
}

func (h HtmlCodec) decode(file *os.File, offset int64) (record, int64, error) {
	//TODO implement me
	panic("implement me")
}
