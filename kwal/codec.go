package kwal

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"os"
	"sync"
)

type Codec interface {
	encode(file *os.File, key string, val []byte, op operation, flags uint8, parent int64, timeStamp int64) (int64, int64, error)
	decode(file *os.File, offset int64) (rec record, nextPos int64, er error)
	initFile(file *os.File) error
	firstOffset() int64
	getValue(file *os.File, entry indexEntry) ([]byte, error)
}

//A record is key, operation, vOffset, vSize

var (
	ErrChecksum    = errors.New("checksum mismatch. Your data is corrupt")
	ErrUnknownFlag = errors.New("unknown flag. Get a new version")
	ErrKeyTooBig   = errors.New("key is too big")
	ErrValueTooBig = errors.New("value is too big")
)

const (
	magic          string = "KLOGBNRYFILEV003" //MUST HAVE LENGTH 16! (not a factorial)
	htmlmagic      string = "<!--KLOG:V001-->"
	recHeaderSize         = 40
	headCheckStart        = 0
	checkStart            = 4
	flagStart             = 8
	operStart             = 9
	keySStart             = 10
	valSStart             = 12
	parOffstart           = 16
	clockStart            = 24
	oldValStart           = 32
)

// Reused by decode, so that checking a value doesn't allocate a new buffer every time.
var copyBuffers = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

type BinaryCodec struct{}

func (b BinaryCodec) firstOffset() int64 {
	return 16
}

func (b BinaryCodec) initFile(file *os.File) error {
	_, err := file.Write([]byte(magic))
	return err
}

func (b BinaryCodec) getValue(file *os.File, entry indexEntry) ([]byte, error) {
	val := make([]byte, entry.size)
	_, err := file.ReadAt(val, entry.offset)
	return val, err
}

func (b BinaryCodec) encode(file *os.File, key string, val []byte, op operation, flags uint8, parent int64, timeStamp int64) (vOff int64, pos int64, err error) {
	if len(key) > math.MaxUint16 {
		return 0, 0, ErrKeyTooBig
	}
	if int64(len(val)) > math.MaxUint32 {
		return 0, 0, ErrValueTooBig
	}
	offset, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, 0, err
	}

	success := false
	defer func() {
		if !success {
			err = errors.Join(err, file.Truncate(offset))
			//cut off the head if it messes up
		}
	}()

	keyBytes := []byte(key)
	bc := crc32.NewIEEE() //body checksum
	hc := crc32.NewIEEE() //head checksum
	buf := make([]byte, recHeaderSize)
	buf[flagStart] = flags
	buf[operStart] = byte(op)
	binary.LittleEndian.PutUint16(buf[keySStart:valSStart], uint16(len(key)))
	binary.LittleEndian.PutUint32(buf[valSStart:parOffstart], uint32(len(val)))
	binary.LittleEndian.PutUint64(buf[parOffstart:clockStart], uint64(parent))
	binary.LittleEndian.PutUint64(buf[clockStart:clockStart+8], uint64(timeStamp))
	bc.Write(keyBytes)
	bc.Write(val)
	//checksum eats key and value
	binary.LittleEndian.PutUint32(buf[checkStart:flagStart], bc.Sum32())
	hc.Write(buf[checkStart:])
	//big checksum eats little checksum and rest of header
	binary.LittleEndian.PutUint32(buf[headCheckStart:checkStart], hc.Sum32())

	_, err = file.Write(buf)
	if err != nil {
		return 0, 0, err
	}
	_, err = file.Write(keyBytes)
	if err != nil {
		return 0, 0, err
	}
	_, err = file.Write(val)
	if err != nil {
		return 0, 0, err
	}

	success = true
	return offset + recHeaderSize + int64(len(key)), offset, nil
}

func (b BinaryCodec) decode(file *os.File, offset int64) (record, int64, error) { //next, error
	buf := make([]byte, recHeaderSize)
	_, err := file.ReadAt(buf, offset)
	if err == io.EOF {
		return record{}, 0, io.ErrUnexpectedEOF
	}
	if err != nil {
		return record{}, 0, err
	}

	headSum := binary.LittleEndian.Uint32(buf[headCheckStart:checkStart])
	headChecker := crc32.NewIEEE()
	headChecker.Write(buf[checkStart:])
	if headSum != headChecker.Sum32() {
		return record{}, 0, ErrChecksum
	}

	checkSum := binary.LittleEndian.Uint32(buf[checkStart:flagStart])
	checkSummer := crc32.NewIEEE() //Works like a writer
	flags := buf[flagStart]
	op := operation(buf[operStart])
	keySize := binary.LittleEndian.Uint16(buf[keySStart:valSStart])
	valSize := binary.LittleEndian.Uint32(buf[valSStart:parOffstart])
	parent := int64(binary.LittleEndian.Uint64(buf[parOffstart:clockStart]))
	timeStamp := int64(binary.LittleEndian.Uint64(buf[clockStart : clockStart+8]))
	keyOffset := offset + recHeaderSize
	valOffset := keyOffset + int64(keySize)
	next := valOffset + int64(valSize)

	key := make([]byte, keySize)
	_, err = file.ReadAt(key, keyOffset)
	if err == io.EOF {
		return record{}, 0, io.ErrUnexpectedEOF
	}
	if err != nil {
		return record{}, 0, err
	}
	checkSummer.Write(key)

	//Wanna see some black magic?
	valueReader := io.NewSectionReader(file, valOffset, int64(valSize))
	copyBuf := copyBuffers.Get().(*[]byte)
	n, err := io.CopyBuffer(checkSummer, valueReader, *copyBuf)
	copyBuffers.Put(copyBuf)
	if err != nil {
		return record{}, 0, err
	}
	if n != int64(valSize) {
		return record{}, 0, io.ErrUnexpectedEOF
	}
	if checkSum != checkSummer.Sum32() {
		return record{}, 0, ErrChecksum
	}
	if flags != 0 {
		return record{}, 0, ErrUnknownFlag
	}

	return record{
		key:       string(key),
		operation: op,
		vOffset:   valOffset,
		vSize:     valSize,
		parent:    parent,
		timestamp: timeStamp}, next, nil
}

type HtmlCodec struct{}

func (h HtmlCodec) getValue(file *os.File, entry indexEntry) ([]byte, error) {
	//TODO implement me
	panic("implement me")
}

func (h HtmlCodec) encode(file *os.File, key string, val []byte, op operation, flags uint8, parent int64, timeStamp int64) (int64, int64, error) {
	//TODO implement me
	panic("implement me")
}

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
