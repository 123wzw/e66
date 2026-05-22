#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_endian.h>
#include <bpf/bpf_tracing.h>
#include <bpf/bpf_core_read.h>

#define ETH_P_IP    0x0800
#define IPPROTO_TCP 6
#define IPPROTO_UDP 17

#define SAMPLE_RATE 10
#define MAX_FLOWS  131072

char LICENSE[] SEC("license") = "Dual BSD/GPL";

struct flow_key {
    __u32 src_ip;
    __u32 dst_ip;
    __u16 dst_port;
    __u8 protocol;
} __attribute__((packed));

struct flow_event {
    __u32 src_ip;
    __u32 dst_ip;
    __u16 src_port;
    __u16 dst_port;
    __u8 protocol;
    __u64 timestamp;
    __u32 pid;
    char comm[16];
} __attribute__((packed));

struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 1 << 24);
} flow_events SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_LRU_PERCPU_HASH);
    __uint(max_entries, MAX_FLOWS);
    __type(key, struct flow_key);
    __type(value, __u64);
} flow_lru SEC(".maps");

struct {
    __uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
    __uint(max_entries, 1);
    __type(key, __u32);
    __type(value, __u64);
} pkt_counter SEC(".maps");

static __always_inline __u64 get_packet_count() {
    __u32 key = 0;
    __u64 *count = bpf_map_lookup_elem(&pkt_counter, &key);
    return count ? *count : 0;
}

static __always_inline void inc_packet_count() {
    __u32 key = 0;
    __u64 *count = bpf_map_lookup_elem(&pkt_counter, &key);
    if (count) {
        *count += 1;
    }
}

static __always_inline int should_sample() {
    inc_packet_count();
    __u64 cnt = get_packet_count();
    return (cnt % SAMPLE_RATE) == 0;
}

static __always_inline int process_packet(struct xdp_md *ctx, void *data, void *data_end) {
    struct ethhdr *eth = data;
    if ((void *)(eth + 1) > data_end) return 0;

    if (eth->h_proto != bpf_htons(ETH_P_IP)) return 0;

    struct iphdr *ip = (struct iphdr *)(eth + 1);
    if ((void *)(ip + 1) > data_end) return 0;

    __u8 protocol = ip->protocol;
    if (protocol != IPPROTO_TCP && protocol != IPPROTO_UDP) return 0;

    __u16 src_port, dst_port;
    if (protocol == IPPROTO_TCP) {
        struct tcphdr *tcp = (struct tcphdr *)(ip + 1);
        if ((void *)(tcp + 1) > data_end) return 0;
        src_port = bpf_ntohs(tcp->source);
        dst_port = bpf_ntohs(tcp->dest);
    } else {
        struct udphdr *udp = (struct udphdr *)(ip + 1);
        if ((void *)(udp + 1) > data_end) return 0;
        src_port = bpf_ntohs(udp->source);
        dst_port = bpf_ntohs(udp->dest);
    }

    struct flow_key key = {
        .src_ip = ip->saddr,
        .dst_ip = ip->daddr,
        .dst_port = dst_port,
        .protocol = protocol,
    };

    __u64 *count = bpf_map_lookup_elem(&flow_lru, &key);
    __u64 now = bpf_ktime_get_ns();
    
    if (count) {
        __sync_fetch_and_add(count, 1);
        if (*count % 100 != 0) {
            return 0;
        }
    } else {
        __u64 init = 1;
        bpf_map_update_elem(&flow_lru, &key, &init, BPF_ANY);
    }

    struct flow_event *event;
    event = bpf_ringbuf_reserve(&flow_events, sizeof(*event), 0);
    if (!event) {
        return 0;
    }

    event->src_ip = ip->saddr;
    event->dst_ip = ip->daddr;
    event->src_port = src_port;
    event->dst_port = dst_port;
    event->protocol = protocol;
    event->timestamp = now;
    event->pid = bpf_get_current_pid_tgid() >> 32;
    bpf_get_current_comm(&event->comm, sizeof(event->comm));

    bpf_ringbuf_submit(event, 0);

    return 0;
}

SEC("xdp")
int xdp_flow_monitor(struct xdp_md *ctx) {
    if (!should_sample()) {
        return XDP_PASS;
    }

    void *data = (void *)(long)ctx->data;
    void *data_end = (void *)(long)ctx->data_end;
    process_packet(ctx, data, data_end);
    return XDP_PASS;
}

SEC("kprobe/tcp_connect")
int BPF_KPROBE(tcp_connect, struct sock *sk) {
    struct flow_event *event;
    event = bpf_ringbuf_reserve(&flow_events, sizeof(*event), 0);
    if (!event) {
        return 0;
    }

    __u16 dst_port = 0;
    __u32 dst_ip = 0;
    
    BPF_CORE_READ_INTO(&dst_port, sk, __sk_common.skc_dport);
    BPF_CORE_READ_INTO(&dst_ip, sk, __sk_common.skc_daddr);

    event->dst_ip = dst_ip;
    event->dst_port = bpf_ntohs(dst_port);
    event->protocol = IPPROTO_TCP;
    event->timestamp = bpf_ktime_get_ns();
    event->pid = bpf_get_current_pid_tgid() >> 32;
    bpf_get_current_comm(&event->comm, sizeof(event->comm));

    bpf_ringbuf_submit(event, 0);
    return 0;
}
