package flow

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"time"

	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"go.uber.org/zap"
)

//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -cflags "-O2 -g -Wall -Werror" bpf ../../ebpf/flow_monitor.bpf.c -- -I../../ebpf

type Collector struct {
	store       *FlowStore
	logger      *zap.Logger
	objs        *bpfObjects
	links       []link.Link
	rd          *ringbuf.Reader
	eventChan   chan *FlowEvent
	workerCount int
	wg          sync.WaitGroup
}

func NewCollector(store *FlowStore, logger *zap.Logger) *Collector {
	return &Collector{
		store:       store,
		logger:      logger,
		workerCount: 4,
		eventChan:   make(chan *FlowEvent, 10000),
	}
}

func (c *Collector) Start(ctx context.Context) error {
	objs := bpfObjects{}
	if err := loadBpfObjects(&objs, nil); err != nil {
		c.logger.Warn("Failed to load eBPF objects, falling back to mock mode", zap.Error(err))
		go c.StartMock(ctx)
		return nil
	}
	c.objs = &objs

	xdpLink, err := link.AttachXDP(link.XDPOptions{
		Program:   objs.XdpFlowMonitor,
		Interface: 1,
		Flags:     link.XDPGenericMode,
	})
	if err != nil {
		c.logger.Warn("Failed to attach XDP", zap.Error(err))
	} else {
		c.links = append(c.links, xdpLink)
	}

	tpLink, err := link.Kprobe("tcp_connect", objs.TcpConnect, nil)
	if err != nil {
		c.logger.Warn("Failed to attach kprobe", zap.Error(err))
	} else {
		c.links = append(c.links, tpLink)
	}

	rd, err := ringbuf.NewReader(objs.FlowEvents)
	if err != nil {
		return err
	}
	c.rd = rd

	c.startWorkers(ctx)

	go c.readEvents(ctx)

	c.logger.Info("Flow collector started with ring buffer and workers",
		zap.Int("workerCount", c.workerCount),
		zap.Int("channelSize", 10000))
	return nil
}

func (c *Collector) startWorkers(ctx context.Context) {
	for i := 0; i < c.workerCount; i++ {
		c.wg.Add(1)
		go func(workerID int) {
			defer c.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case event, ok := <-c.eventChan:
					if !ok {
						return
					}
					c.store.Add(event)
				}
			}
		}(i)
	}
}

func (c *Collector) readEvents(ctx context.Context) {
	buf := make([]byte, 256)
	for {
		select {
		case <-ctx.Done():
			return
		default:
			record, err := c.rd.Read()
			if err != nil {
				if err == ringbuf.ErrClosed {
					return
				}
				c.logger.Error("Error reading ring buffer", zap.Error(err))
				time.Sleep(10 * time.Millisecond)
				continue
			}

			if len(record.RawSample) < 34 {
				continue
			}

			copy(buf, record.RawSample)
			event := c.parseEvent(buf[:len(record.RawSample)])
			if event != nil {
				select {
				case c.eventChan <- event:
				default:
					c.logger.Warn("Event channel full, dropping event")
				}
			}
		}
	}
}

func (c *Collector) parseEvent(data []byte) *FlowEvent {
	if len(data) < 34 {
		return nil
	}
	
	srcIP := make(net.IP, 4)
	binary.BigEndian.PutUint32(srcIP, binary.LittleEndian.Uint32(data[0:4]))
	
	dstIP := make(net.IP, 4)
	binary.BigEndian.PutUint32(dstIP, binary.LittleEndian.Uint32(data[4:8]))

	srcPort := binary.LittleEndian.Uint16(data[8:10])
	dstPort := binary.LittleEndian.Uint16(data[10:12])
	proto := data[12]

	comm := make([]byte, 16)
	copy(comm, data[18:34])

	return &FlowEvent{
		SrcIP:     srcIP,
		DstIP:     dstIP,
		SrcPort:   srcPort,
		DstPort:   dstPort,
		Proto:     Protocol(proto),
		Timestamp: time.Now(),
		PID:       binary.LittleEndian.Uint32(data[14:18]),
		Comm:      string(comm),
	}
}

func (c *Collector) Stop() {
	close(c.eventChan)
	c.wg.Wait()
	
	if c.rd != nil {
		c.rd.Close()
	}
	for _, l := range c.links {
		l.Close()
	}
	if c.objs != nil {
		c.objs.Close()
	}
	c.logger.Info("Flow collector stopped")
}

func (c *Collector) StartMock(ctx context.Context) {
	c.logger.Info("Starting mock flow collector (eBPF not available)")
	
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	mockFlows := []struct {
		srcIP   string
		dstIP   string
		srcPort uint16
		dstPort uint16
		proto   Protocol
	}{
		{"10.244.1.2", "10.244.1.3", 54321, 8080, ProtocolTCP},
		{"10.244.1.3", "10.244.1.4", 34567, 5432, ProtocolTCP},
		{"10.244.1.2", "10.244.1.5", 45678, 6379, ProtocolTCP},
		{"10.244.1.4", "10.244.1.2", 12345, 80, ProtocolTCP},
		{"10.244.1.3", "10.244.1.5", 23456, 53, ProtocolUDP},
		{"10.244.1.6", "10.244.1.2", 34567, 443, ProtocolTCP},
		{"10.244.1.7", "10.244.1.3", 45678, 8080, ProtocolTCP},
		{"10.244.1.2", "10.244.1.8", 56789, 9200, ProtocolTCP},
		{"10.244.1.9", "10.244.1.3", 34567, 3306, ProtocolTCP},
		{"10.244.1.10", "10.244.1.2", 23456, 8080, ProtocolTCP},
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, mf := range mockFlows {
				event := &FlowEvent{
					SrcIP:     parseIP(mf.srcIP),
					DstIP:     parseIP(mf.dstIP),
					SrcPort:   mf.srcPort,
					DstPort:   mf.dstPort,
					Proto:     mf.proto,
					Timestamp: time.Now(),
					PID:       1234,
					Comm:      "mock",
				}
				c.store.Add(event)
			}
			c.logger.Debug("Added mock flow events", zap.Int("count", len(mockFlows)))
		}
	}
}

func parseIP(s string) net.IP {
	return net.ParseIP(s).To4()
}
