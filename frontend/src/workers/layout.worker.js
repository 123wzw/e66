class ForceLayout {
  constructor(options = {}) {
    this.nodes = [];
    this.links = [];
    this.nodeMap = new Map();
    
    this.width = options.width || 800;
    this.height = options.height || 600;
    
    this.repulsionStrength = options.repulsionStrength || -400;
    this.attractionStrength = options.attractionStrength || 0.01;
    this.centerStrength = options.centerStrength || 0.01;
    this.damping = options.damping || 0.9;
    this.maxVelocity = options.maxVelocity || 10;
    
    this.iterationsPerTick = options.iterationsPerTick || 5;
    this.currentIteration = 0;
    this.maxIterations = options.maxIterations || 200;
    
    this.isRunning = false;
    this.convergenceThreshold = 0.1;
    this.lastTotalEnergy = Infinity;
  }

  setData(nodes, links) {
    this.nodeMap.clear();
    
    this.nodes = nodes.map((node, index) => {
      const existing = this.nodeMap.get(node.id);
      this.nodeMap.set(node.id, index);
      return {
        ...node,
        index,
        x: existing ? existing.x : (Math.random() - 0.5) * this.width,
        y: existing ? existing.y : (Math.random() - 0.5) * this.height,
        vx: 0,
        vy: 0,
        cluster: node.cluster || this.detectCluster(node)
      };
    });

    this.links = links.map(link => ({
      ...link,
      sourceIndex: this.nodeMap.get(link.source),
      targetIndex: this.nodeMap.get(link.target)
    })).filter(link => 
      link.sourceIndex !== undefined && link.targetIndex !== undefined
    );

    this.applyClusterInitialPositions();
    
    return this.nodes;
  }

  detectCluster(node) {
    if (node.namespace) return node.namespace;
    if (node.labels && node.labels.app) return node.labels.app;
    return 'default';
  }

  applyClusterInitialPositions() {
    const clusters = new Map();
    const centerX = this.width / 2;
    const centerY = this.height / 2;
    const radius = Math.min(this.width, this.height) / 3;

    this.nodes.forEach(node => {
      if (!clusters.has(node.cluster)) {
        const angle = (clusters.size * 2 * Math.PI) / 8;
        clusters.set(node.cluster, {
          cx: centerX + radius * Math.cos(angle),
          cy: centerY + radius * Math.sin(angle)
        });
      }
      const cluster = clusters.get(node.cluster);
      node.x = cluster.cx + (Math.random() - 0.5) * 80;
      node.y = cluster.cy + (Math.random() - 0.5) * 80;
    });
  }

  calculateForces() {
    const n = this.nodes.length;
    
    for (let i = 0; i < n; i++) {
      this.nodes[i].vx = 0;
      this.nodes[i].vy = 0;
    }

    const cellSize = 100;
    const grid = new Map();
    
    this.nodes.forEach((node, i) => {
      const cellX = Math.floor(node.x / cellSize);
      const cellY = Math.floor(node.y / cellSize);
      const key = `${cellX},${cellY}`;
      if (!grid.has(key)) grid.set(key, []);
      grid.get(key).push(i);
    });

    for (let i = 0; i < n; i++) {
      const nodeA = this.nodes[i];
      const cellX = Math.floor(nodeA.x / cellSize);
      const cellY = Math.floor(nodeA.y / cellSize);
      
      for (let dx = -1; dx <= 1; dx++) {
        for (let dy = -1; dy <= 1; dy++) {
          const key = `${cellX + dx},${cellY + dy}`;
          const cell = grid.get(key);
          if (!cell) continue;
          
          for (const j of cell) {
            if (j <= i) continue;
            const nodeB = this.nodes[j];
            this.applyRepulsion(nodeA, nodeB);
          }
        }
      }
    }

    for (const link of this.links) {
      const source = this.nodes[link.sourceIndex];
      const target = this.nodes[link.targetIndex];
      this.applyAttraction(source, target, link.weight || 1);
    }

    const centerX = this.width / 2;
    const centerY = this.height / 2;
    for (let i = 0; i < n; i++) {
      const node = this.nodes[i];
      node.vx += (centerX - node.x) * this.centerStrength;
      node.vy += (centerY - node.y) * this.centerStrength;
    }
  }

  applyRepulsion(a, b) {
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const dist = Math.sqrt(dx * dx + dy * dy) || 1;
    const force = this.repulsionStrength / (dist * dist);
    
    const fx = (dx / dist) * force;
    const fy = (dy / dist) * force;
    
    a.vx -= fx;
    a.vy -= fy;
    b.vx += fx;
    b.vy += fy;
  }

  applyAttraction(source, target, weight) {
    const dx = target.x - source.x;
    const dy = target.y - source.y;
    const dist = Math.sqrt(dx * dx + dy * dy) || 1;
    const force = dist * this.attractionStrength * weight;
    
    const fx = (dx / dist) * force;
    const fy = (dy / dist) * force;
    
    source.vx += fx;
    source.vy += fy;
    target.vx -= fx;
    target.vy -= fy;
  }

  updatePositions() {
    let totalEnergy = 0;
    
    for (const node of this.nodes) {
      const speed = Math.sqrt(node.vx * node.vx + node.vy * node.vy);
      if (speed > this.maxVelocity) {
        node.vx = (node.vx / speed) * this.maxVelocity;
        node.vy = (node.vy / speed) * this.maxVelocity;
      }
      
      node.vx *= this.damping;
      node.vy *= this.damping;
      
      node.x += node.vx;
      node.y += node.vy;
      
      totalEnergy += node.vx * node.vx + node.vy * node.vy;
      
      node.x = Math.max(20, Math.min(this.width - 20, node.x));
      node.y = Math.max(20, Math.min(this.height - 20, node.y));
    }
    
    return totalEnergy;
  }

  tick() {
    for (let i = 0; i < this.iterationsPerTick; i++) {
      this.calculateForces();
      const energy = this.updatePositions();
      this.currentIteration++;
      
      if (this.currentIteration >= this.maxIterations) {
        return false;
      }
      
      const energyDiff = Math.abs(this.lastTotalEnergy - energy);
      if (energyDiff < this.convergenceThreshold && this.currentIteration > 50) {
        return false;
      }
      this.lastTotalEnergy = energy;
    }
    
    return true;
  }

  start() {
    this.isRunning = true;
    this.currentIteration = 0;
    this.lastTotalEnergy = Infinity;
    this.run();
  }

  run() {
    if (!this.isRunning) return;
    
    const hasMore = this.tick();
    
    self.postMessage({
      type: 'tick',
      nodes: this.nodes.map(n => ({
        id: n.id,
        x: n.x,
        y: n.y,
        vx: n.vx,
        vy: n.vy
      })),
      iteration: this.currentIteration,
      converged: !hasMore
    });
    
    if (hasMore) {
      setTimeout(() => this.run(), 16);
    }
  }

  stop() {
    this.isRunning = false;
  }

  updateSize(width, height) {
    this.width = width;
    this.height = height;
  }
}

let layout = null;

self.onmessage = function(e) {
  switch (e.data.type) {
    case 'init':
      layout = new ForceLayout(e.data.options);
      break;
      
    case 'setData':
      if (layout) {
        const nodes = layout.setData(e.data.nodes, e.data.links);
        self.postMessage({
          type: 'initialized',
          nodes: nodes.map(n => ({ id: n.id, x: n.x, y: n.y }))
        });
      }
      break;
      
    case 'start':
      if (layout) layout.start();
      break;
      
    case 'stop':
      if (layout) layout.stop();
      break;
      
    case 'updateSize':
      if (layout) layout.updateSize(e.data.width, e.data.height);
      break;
      
    case 'drag':
      if (layout && e.data.nodeId !== undefined) {
        const idx = layout.nodeMap.get(e.data.nodeId);
        if (idx !== undefined) {
          layout.nodes[idx].x = e.data.x;
          layout.nodes[idx].y = e.data.y;
          layout.nodes[idx].vx = 0;
          layout.nodes[idx].vy = 0;
        }
      }
      break;
  }
};
