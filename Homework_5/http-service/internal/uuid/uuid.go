package uuid

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"time"
)

type UUID [16]byte

func NewV7() UUID {
	var id UUID

	_, _ = rand.Read(id[:])
	timestamp := uint64(time.Now().UnixMilli())
	binary.BigEndian.PutUint32(id[0:4], uint32(timestamp>>16))
	binary.BigEndian.PutUint16(id[4:6], uint16(timestamp))
	id[6] = id[6]&0x0f | 0x70
	id[8] = id[8]&0x3f | 0x80

	return id
}

func (id UUID) String() string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:16])
}
