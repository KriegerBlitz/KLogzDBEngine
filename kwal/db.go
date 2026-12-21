package kwal

import (
	"errors"
	"os"
)

type Database struct {
	index map[string]indexEntry
	AOL   *os.File
	codec Codec
} //AOL entry: 12 bytes: checksum(4)/operation(1)/flags(1)/keylength(2)/vallength(4)

type indexEntry struct {
	offset int64
	size   uint32
}

type record struct {
	key       string
	operation operation
	vOffset   int64
	vSize     uint32
}

type operation uint8

const (
	opInvalid operation = iota
	opInsert
	opDelete
)

func Open(path string, html bool) (*Database, error) {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_RDWR|os.O_CREATE, 0600)
	//last number is octal permissions, it means owner can read and write, no one else can do shit.
	if err != nil {
		return nil, err
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if info.Size() == 0 {
		if html {
			return &Database{index: make(map[string]indexEntry), codec: &HtmlCodec{}}, nil
		}
		return &Database{index: make(map[string]indexEntry), codec: &BinaryCodec{}}, nil
	}

	var codec Codec
	buff := make([]byte, 16)
	_, err = file.ReadAt(buff, 0)
	if err != nil {
		file.Close()
		return nil, err

	}
	switch string(buff) {
	case "KLOGBNRYFILEV001":
		codec = BinaryCodec{}
	case "<!--KLOG:V001-->":
		codec = HtmlCodec{}
	default:
		return nil, errors.New("unknown format")
	}

	index := make(map[string]indexEntry)
	offset := int64(16)

	for offset < info.Size() {
		rec, next, err := codec.decode(file, offset)
		if err != nil {
			file.Close()
			return nil, err
		}
		switch rec.operation {
		case opInsert:
			index[rec.key] = indexEntry{
				offset: rec.vOffset,
				size:   rec.vSize,
			}
		case opDelete:
			delete(index, rec.key)
		default:
			return nil, errors.New("unknown operation")
		}

		offset = next
	}

	return &Database{index: index, AOL: file}, nil
}
