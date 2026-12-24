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
	// encode returns the finished record, and where the value starts inside it. It doesn't touch the file.
	// It ignores rec.vOffset and rec.vSize. Only decode fills those in.
	encode(rec record, val []byte, flags uint8) (buff []byte, valStart int64, err error)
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
	oldRecStart           = 32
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

func (b BinaryCodec) encode(rec record, val []byte, flags uint8) (buff []byte, valStart int64, err error) {
	if len(rec.key) > math.MaxUint16 {
		return nil, 0, ErrKeyTooBig
	}
	if int64(len(val)) > math.MaxUint32 {
		return nil, 0, ErrValueTooBig
	}

	keyEnd := recHeaderSize + len(rec.key)
	buff = make([]byte, keyEnd+len(val))
	copy(buff[recHeaderSize:], rec.key)
	copy(buff[keyEnd:], val)

	buff[flagStart] = flags
	buff[operStart] = byte(rec.operation)
	binary.LittleEndian.PutUint16(buff[keySStart:valSStart], uint16(len(rec.key)))
	binary.LittleEndian.PutUint32(buff[valSStart:parOffstart], uint32(len(val)))
	binary.LittleEndian.PutUint64(buff[parOffstart:clockStart], uint64(rec.parent))
	binary.LittleEndian.PutUint64(buff[clockStart:oldRecStart], uint64(rec.timestamp))
	binary.LittleEndian.PutUint64(buff[oldRecStart:recHeaderSize], uint64(rec.oldRecPos))

	//i don't need the objects anymore
	binary.LittleEndian.PutUint32(buff[checkStart:flagStart], crc32.ChecksumIEEE(buff[recHeaderSize:]))
	binary.LittleEndian.PutUint32(buff[headCheckStart:checkStart], crc32.ChecksumIEEE(buff[checkStart:recHeaderSize]))

	return buff, int64(keyEnd), nil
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
	oldRecPos := int64(binary.LittleEndian.Uint64(buf[oldRecStart:recHeaderSize]))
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
		timestamp: timeStamp,
		oldRecPos: oldRecPos}, next, nil
}

type HtmlCodec struct{}

func (h HtmlCodec) getValue(file *os.File, entry indexEntry) ([]byte, error) {
	//TODO implement me
	panic("implement me")
}

func (h HtmlCodec) encode(rec record, val []byte, flags uint8) (buff []byte, valStart int64, err error) {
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
