#ifndef FLOW_MONITOR_BPF_H
#define FLOW_MONITOR_BPF_H

#include <linux/types.h>

#define IPPROTO_TCP 6
#define IPPROTO_UDP 17

struct flow_key {
    __u32 src_ip;
    __u32 dst_ip;
    __u16 src_port;
    __u16 dst_port;
    __u8 protocol;
};

struct flow_event {
    __u32 src_ip;
    __u32 dst_ip;
    __u16 src_port;
    __u16 dst_port;
    __u8 protocol;
    __u64 timestamp;
    __u32 pid;
    char comm[16];
};

#endif
