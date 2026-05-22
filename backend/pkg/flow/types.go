package flow

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"time"
)

type Protocol uint8

const (
	ProtocolTCP Protocol = 6
	ProtocolUDP Protocol = 17
)

func (p Protocol) String() string {
	switch p {
	case ProtocolTCP:
		return "TCP"
	case ProtocolUDP:
		return "UDP"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", p)
	}
}

type FlowKey struct {
	SrcIP   net.IP
	DstIP   net.IP
	SrcPort uint16
	DstPort uint16
	Proto   Protocol
}

func (k FlowKey) String() string {
	return fmt.Sprintf("%s:%d -> %s:%d (%s)",
		k.SrcIP, k.SrcPort, k.DstIP, k.DstPort, k.Proto)
}

type FlowEvent struct {
	SrcIP     net.IP
	DstIP     net.IP
	SrcPort   uint16
	DstPort   uint16
	Proto     Protocol
	Timestamp time.Time
	PID       uint32
	Comm      string
	Count     uint64
}

type FlowStore struct {
	mu    sync.RWMutex
	flows map[FlowKey]*FlowEvent
}

func NewFlowStore() *FlowStore {
	return &FlowStore{
		flows: make(map[FlowKey]*FlowEvent),
	}
}

func (s *FlowStore) Add(event *FlowEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := FlowKey{
		SrcIP:   event.SrcIP,
		DstIP:   event.DstIP,
		SrcPort: event.SrcPort,
		DstPort: event.DstPort,
		Proto:   event.Proto,
	}

	if existing, ok := s.flows[key]; ok {
		existing.Count++
		existing.Timestamp = event.Timestamp
	} else {
		event.Count = 1
		s.flows[key] = event
	}
}

func (s *FlowStore) GetAll() []*FlowEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*FlowEvent, 0, len(s.flows))
	for _, flow := range s.flows {
		result = append(result, flow)
	}
	return result
}

func (s *FlowStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flows = make(map[FlowKey]*FlowEvent)
}

type RawFlowEvent struct {
	SrcIP     uint32
	DstIP     uint32
	SrcPort   uint16
	DstPort   uint16
	Proto     uint8
	Timestamp uint64
	PID       uint32
	Comm      [16]byte
}

func (r *RawFlowEvent) ToFlowEvent() *FlowEvent {
	return &FlowEvent{
		SrcIP:     intToIP(r.SrcIP),
		DstIP:     intToIP(r.DstIP),
		SrcPort:   r.SrcPort,
		DstPort:   r.DstPort,
		Proto:     Protocol(r.Proto),
		Timestamp: time.Now(),
		PID:       r.PID,
		Comm:      string(r.Comm[:]),
	}
}

func intToIP(ip uint32) net.IP {
	result := make(net.IP, 4)
	binary.BigEndian.PutUint32(result, ip)
	return result
}
