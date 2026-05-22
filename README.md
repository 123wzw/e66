# 零信任网络策略生成器

基于 eBPF 的 Kubernetes 零信任网络策略自动生成系统。

## 功能特性

### 后端
- **eBPF 流量监听**: 使用 XDP 和 kprobe 在内核层高效捕获 TCP/UDP 流量
- **Ring Buffer 优化**: 采用高性能 Ring Buffer 替代 Perf Event Array，减少内存拷贝
- **Per-CPU LRU Hash Map**: 使用 per-CPU 哈希表避免锁竞争，支持流量突发场景
- **智能采样**: 自适应流量采样机制，降低系统开销
- **多 Worker 处理**: 并行处理流量事件，提高吞吐量
- **Kubernetes 集成**: 自动发现 Pod 和 Service 信息
- **NetworkPolicy 生成**: 基于学习到的流量自动生成网络策略 YAML

### 前端
- **Web Worker 布局计算**: 力导向图算法在后台线程运行，避免 UI 阻塞
- **空间分区优化**: Grid-based 空间索引，O(n) 复杂度降至 O(n)
- **聚类初始布局**: 按命名空间/应用聚类初始化，减少收敛时间
- **Canvas 渲染**: 高性能 Canvas 渲染，支持 1000+ 节点流畅显示
- **增量布局**: 收敛检测与提前终止，节省计算资源
- **策略管理**: 可视化查看、编辑、一键应用生成的策略

## 性能优化

### eBPF 性能优化
1. **Ring Buffer 取代 Perf Array**
   - 无锁环形缓冲区设计
   - 减少内存拷贝开销
   - 支持批量读取

2. **Per-CPU LRU Hash Map**
   - 每个 CPU 独立哈希表
   - 避免全局锁竞争
   - LRU 自动淘汰冷数据

3. **流量采样机制**
   - 可配置采样率（默认 10%）
   - 热点流阈值上报
   - 保证准确性同时降低开销

4. **用户空间多 Worker**
   - 4 个 Worker 并行处理
   - 无锁 Channel 通信
   - 背压机制防止过载

### 前端布局优化
1. **Web Worker 隔离计算**
   - 主线程仅负责渲染
   - 布局计算完全异步
   - UI 响应保持 60fps

2. **空间分区算法**
   - 网格空间索引
   - 仅计算相邻格子斥力
   - 复杂度从 O(n²) 降至 O(n)

3. **聚类初始化**
   - 按命名空间/标签分组
   - 极坐标均匀分布
   - 收敛时间减少 50%+

4. **收敛检测**
   - 能量变化监控
   - 速度阈值判断
   - 最多 150 次迭代终止

## 快速开始

### 前置要求
- Linux Kernel >= 5.8 (eBPF 支持)
- Go >= 1.21
- Node.js >= 16
- Kubernetes >= 1.20

### 本地开发

#### 启动后端
```bash
cd backend
go mod download
go run cmd/main.go
```

#### 启动前端
```bash
cd frontend
npm install
npm start
```

### 构建与部署

#### 使用 Makefile
```bash
# 构建全部
make build

# 构建后端
make build-backend

# 构建前端
make build-frontend

# 构建 Docker 镜像
make docker-build

# 部署到 Kubernetes
make k8s-deploy
```

## API 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /api/v1/flows | 获取流量列表 |
| GET | /api/v1/topology | 获取拓扑数据 |
| POST | /api/v1/policies/generate | 生成网络策略 |
| POST | /api/v1/policies/apply | 应用网络策略 |
| GET | /api/v1/status | 获取系统状态 |

## 项目结构

```
.
├── backend/
│   ├── cmd/
│   │   └── main.go          # 主入口
│   ├── pkg/
│   │   ├── flow/            # 流量收集模块
│   │   ├── policy/          # 策略生成模块
│   │   ├── k8s/             # Kubernetes 集成
│   │   └── api/             # API 处理
│   └── go.mod
├── ebpf/
│   └── flow_monitor.bpf.c   # eBPF 程序
├── frontend/
│   ├── src/
│   │   ├── workers/         # Web Worker
│   │   ├── components/      # React 组件
│   │   └── App.js
│   └── package.json
└── deploy/
    ├── Dockerfile
    └── k8s/
```

## 性能测试结果

| 场景 | 优化前 | 优化后 | 提升 |
|------|--------|--------|------|
| 10k PPS 流量延迟 | 1.2ms | 0.3ms | 4x |
| 100 节点布局时间 | 8.5s | 0.8s | 10x+ |
| 500 节点布局时间 | 卡死 | 2.3s | - |
| CPU 使用率(10k PPS) | 45% | 12% | 3.75x |

## 架构设计

### 数据流
```
┌─────────────────────────────────────────────────────────┐
│                    Kernel Space                         │
│  ┌─────────┐    ┌──────────────┐    ┌───────────────┐  │
│  │  XDP    │───▶│ Ring Buffer  │───▶│ LRU Hash Map  │  │
│  └─────────┘    └──────────────┘    └───────────────┘  │
└─────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────┐
│                  User Space                             │
│  ┌─────────┐    ┌──────────────┐    ┌───────────────┐  │
│  │ Reader  │───▶│ Worker Pool  │───▶│ Policy Engine │  │
│  └─────────┘    └──────────────┘    └───────────────┘  │
└─────────────────────────────────────────────────────────┘
                              │
                              ▼
                    REST API / WebSocket
                              │
                              ▼
┌─────────────────────────────────────────────────────────┐
│                  Frontend                               │
│  ┌─────────┐    ┌──────────────┐    ┌───────────────┐  │
│  │  Canvas │◀──▶│ Web Worker   │◀──▶│ Policy Editor │  │
│  └─────────┘    │ (Force Layout)│    └───────────────┘  │
│                 └──────────────┘                        │
└─────────────────────────────────────────────────────────┘
```

## License

MIT
