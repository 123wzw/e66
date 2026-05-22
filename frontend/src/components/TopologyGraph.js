import React, { useRef, useEffect, useState, useCallback, useMemo } from 'react';
import { Box, Chip, Tooltip, CircularProgress, Typography } from '@mui/material';

const CLUSTER_COLORS = [
  '#3b82f6', '#ef4444', '#10b981', '#f59e0b',
  '#8b5cf6', '#ec4899', '#06b6d4', '#84cc16'
];

const DENIED_COLOR = '#ef4444';
const ALLOWED_COLOR = '#10b981';

const TopologyGraph = ({ nodes, links, deniedLinks = [], onNodeClick, onLinkClick, showSimulation = false }) => {
  const canvasRef = useRef(null);
  const containerRef = useRef(null);
  const workerRef = useRef(null);
  const animationRef = useRef(null);
  
  const [nodePositions, setNodePositions] = useState(new Map());
  const [isLoading, setIsLoading] = useState(true);
  const [isConverged, setIsConverged] = useState(false);
  const [hoveredNode, setHoveredNode] = useState(null);
  const [hoveredLink, setHoveredLink] = useState(null);
  const [draggedNode, setDraggedNode] = useState(null);
  const [dimensions, setDimensions] = useState({ width: 800, height: 600 });

  const deniedLinkSet = useMemo(() => {
    const set = new Set();
    deniedLinks.forEach(dl => {
      set.add(`${dl.srcIp}-${dl.dstIp}`);
      set.add(`${dl.dstIp}-${dl.srcIp}`);
    });
    return set;
  }, [deniedLinks]);

  const nodeMap = useMemo(() => {
    const map = new Map();
    nodes.forEach(node => map.set(node.id, node));
    return map;
  }, [nodes]);

  const linkMap = useMemo(() => {
    const map = new Map();
    links.forEach(link => {
      const key = `${link.source}-${link.target}`;
      map.set(key, link);
    });
    return map;
  }, [links]);

  useEffect(() => {
    workerRef.current = new Worker(new URL('../workers/layout.worker.js', import.meta.url));
    
    workerRef.current.postMessage({
      type: 'init',
      options: {
        width: dimensions.width,
        height: dimensions.height,
        iterationsPerTick: 5,
        maxIterations: 150
      }
    });

    workerRef.current.onmessage = (e) => {
      switch (e.data.type) {
        case 'initialized':
          const positions = new Map();
          e.data.nodes.forEach(n => positions.set(n.id, { x: n.x, y: n.y }));
          setNodePositions(positions);
          setIsLoading(false);
          break;
          
        case 'tick':
          const newPositions = new Map();
          e.data.nodes.forEach(n => {
            newPositions.set(n.id, { x: n.x, y: n.y });
          });
          setNodePositions(newPositions);
          
          if (e.data.converged) {
            setIsConverged(true);
          }
          break;
      }
    };

    return () => {
      if (workerRef.current) {
        workerRef.current.postMessage({ type: 'stop' });
        workerRef.current.terminate();
      }
      if (animationRef.current) {
        cancelAnimationFrame(animationRef.current);
      }
    };
  }, [dimensions]);

  useEffect(() => {
    if (workerRef.current && nodes.length > 0) {
      setIsLoading(true);
      setIsConverged(false);
      
      workerRef.current.postMessage({
        type: 'setData',
        nodes: nodes,
        links: links
      });
    }
  }, [nodes, links]);

  useEffect(() => {
    if (!isLoading && nodePositions.size > 0 && !isConverged) {
      workerRef.current?.postMessage({ type: 'start' });
    }
  }, [isLoading, nodePositions.size, isConverged]);

  useEffect(() => {
    const updateDimensions = () => {
      if (containerRef.current) {
        const rect = containerRef.current.getBoundingClientRect();
        setDimensions({
          width: rect.width,
          height: rect.height
        });
        workerRef.current?.postMessage({
          type: 'updateSize',
          width: rect.width,
          height: rect.height
        });
      }
    };

    updateDimensions();
    window.addEventListener('resize', updateDimensions);
    return () => window.removeEventListener('resize', updateDimensions);
  }, []);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || nodePositions.size === 0) return;

    const ctx = canvas.getContext('2d');
    ctx.clearRect(0, 0, dimensions.width, dimensions.height);

    const draw = () => {
      ctx.clearRect(0, 0, dimensions.width, dimensions.height);
      
      links.forEach(link => {
        const sourcePos = nodePositions.get(link.source);
        const targetPos = nodePositions.get(link.target);
        if (!sourcePos || !targetPos) return;

        const linkKey = `${link.source}-${link.target}`;
        const isDenied = deniedLinkSet.has(linkKey);
        const isHovered = hoveredLink === linkKey;
        
        const lineWidth = isHovered ? 4 : Math.min(3, (link.weight || 1) + 0.5);
        
        let strokeColor;
        if (showSimulation && isDenied) {
          strokeColor = isHovered ? '#dc2626' : DENIED_COLOR;
        } else {
          strokeColor = isHovered ? '#2563eb' : 'rgba(59, 130, 246, 0.6)';
        }
        
        const gradient = ctx.createLinearGradient(
          sourcePos.x, sourcePos.y, targetPos.x, targetPos.y
        );
        if (showSimulation && isDenied) {
          gradient.addColorStop(0, DENIED_COLOR);
          gradient.addColorStop(1, DENIED_COLOR);
        } else {
          gradient.addColorStop(0, 'rgba(59, 130, 246, 0.6)');
          gradient.addColorStop(1, 'rgba(16, 185, 129, 0.6)');
        }
        
        ctx.beginPath();
        ctx.strokeStyle = gradient;
        ctx.lineWidth = lineWidth;
        
        if (showSimulation && isDenied) {
          ctx.setLineDash([8, 4]);
        }
        
        ctx.moveTo(sourcePos.x, sourcePos.y);
        ctx.lineTo(targetPos.x, targetPos.y);
        ctx.stroke();
        ctx.setLineDash([]);

        const angle = Math.atan2(targetPos.y - sourcePos.y, targetPos.x - sourcePos.x);
        const arrowLength = showSimulation && isDenied ? 10 : 8;
        const arrowX = targetPos.x - 15 * Math.cos(angle);
        const arrowY = targetPos.y - 15 * Math.sin(angle);
        
        ctx.beginPath();
        ctx.fillStyle = showSimulation && isDenied ? DENIED_COLOR : 'rgba(16, 185, 129, 0.8)';
        ctx.moveTo(arrowX, arrowY);
        ctx.lineTo(
          arrowX - arrowLength * Math.cos(angle - Math.PI / 6),
          arrowY - arrowLength * Math.sin(angle - Math.PI / 6)
        );
        ctx.lineTo(
          arrowX - arrowLength * Math.cos(angle + Math.PI / 6),
          arrowY - arrowLength * Math.sin(angle + Math.PI / 6)
        );
        ctx.closePath();
        ctx.fill();

        if (showSimulation && isDenied && isHovered) {
          const midX = (sourcePos.x + targetPos.x) / 2;
          const midY = (sourcePos.y + targetPos.y) / 2;
          
          ctx.beginPath();
          ctx.fillStyle = DENIED_COLOR;
          ctx.arc(midX, midY - 15, 10, 0, Math.PI * 2);
          ctx.fill();
          
          ctx.fillStyle = 'white';
          ctx.font = 'bold 12px Arial';
          ctx.textAlign = 'center';
          ctx.textBaseline = 'middle';
          ctx.fillText('!', midX, midY - 15);
        }
      });

      nodes.forEach(node => {
        const pos = nodePositions.get(node.id);
        if (!pos) return;

        const isHovered = hoveredNode === node.id;
        const clusterIndex = Math.abs(hashCode(node.cluster || node.namespace || 'default')) % CLUSTER_COLORS.length;
        const color = CLUSTER_COLORS[clusterIndex];
        const radius = isHovered ? 18 : 14;

        ctx.beginPath();
        ctx.fillStyle = 'rgba(0, 0, 0, 0.1)';
        ctx.arc(pos.x + 2, pos.y + 2, radius, 0, Math.PI * 2);
        ctx.fill();

        ctx.beginPath();
        ctx.fillStyle = color;
        ctx.arc(pos.x, pos.y, radius, 0, Math.PI * 2);
        ctx.fill();

        ctx.beginPath();
        ctx.strokeStyle = 'rgba(255, 255, 255, 0.8)';
        ctx.lineWidth = 2;
        ctx.arc(pos.x, pos.y, radius - 3, 0, Math.PI * 2);
        ctx.stroke();

        if (isHovered) {
          ctx.beginPath();
          ctx.strokeStyle = color;
          ctx.lineWidth = 2;
          ctx.setLineDash([4, 4]);
          ctx.arc(pos.x, pos.y, radius + 5, 0, Math.PI * 2);
          ctx.stroke();
          ctx.setLineDash([]);
        }

        if (node.type === 'service') {
          ctx.fillStyle = '#fff';
          ctx.font = 'bold 10px Arial';
          ctx.textAlign = 'center';
          ctx.textBaseline = 'middle';
          ctx.fillText('S', pos.x, pos.y);
        }

        if (isHovered || nodes.length <= 20) {
          ctx.fillStyle = '#374151';
          ctx.font = isHovered ? 'bold 11px Arial' : '10px Arial';
          ctx.textAlign = 'center';
          ctx.fillText(
            node.name?.length > 12 ? node.name.substring(0, 12) + '...' : (node.name || node.id),
            pos.x,
            pos.y + radius + 12
          );
        }
      });

      if (!isConverged) {
        animationRef.current = requestAnimationFrame(draw);
      }
    };

    draw();

    return () => {
      if (animationRef.current) {
        cancelAnimationFrame(animationRef.current);
      }
    };
  }, [nodePositions, links, nodes, hoveredNode, hoveredLink, dimensions, isConverged, showSimulation, deniedLinkSet]);

  const getMousePos = useCallback((e) => {
    const canvas = canvasRef.current;
    const rect = canvas.getBoundingClientRect();
    return {
      x: e.clientX - rect.left,
      y: e.clientY - rect.top
    };
  }, []);

  const detectHoveredLink = useCallback((pos) => {
    for (const link of links) {
      const sourcePos = nodePositions.get(link.source);
      const targetPos = nodePositions.get(link.target);
      if (!sourcePos || !targetPos) continue;

      const A = pos.x - sourcePos.x;
      const B = pos.y - sourcePos.y;
      const C = targetPos.x - sourcePos.x;
      const D = targetPos.y - sourcePos.y;

      const dot = A * C + B * D;
      const lenSq = C * C + D * D;
      let param = -1;

      if (lenSq !== 0) param = dot / lenSq;

      let xx, yy;

      if (param < 0) {
        xx = sourcePos.x;
        yy = sourcePos.y;
      } else if (param > 1) {
        xx = targetPos.x;
        yy = targetPos.y;
      } else {
        xx = sourcePos.x + param * C;
        yy = sourcePos.y + param * D;
      }

      const dx = pos.x - xx;
      const dy = pos.y - yy;
      const distance = Math.sqrt(dx * dx + dy * dy);

      if (distance < 10) {
        return `${link.source}-${link.target}`;
      }
    }
    return null;
  }, [links, nodePositions]);

  const handleMouseMove = useCallback((e) => {
    const pos = getMousePos(e);
    
    if (draggedNode) {
      workerRef.current?.postMessage({
        type: 'drag',
        nodeId: draggedNode,
        x: pos.x,
        y: pos.y
      });
      setNodePositions(prev => {
        const newMap = new Map(prev);
        newMap.set(draggedNode, { x: pos.x, y: pos.y });
        return newMap;
      });
      return;
    }

    let foundNode = null;
    for (const node of nodes) {
      const nodePos = nodePositions.get(node.id);
      if (!nodePos) continue;
      
      const dx = pos.x - nodePos.x;
      const dy = pos.y - nodePos.y;
      const distance = Math.sqrt(dx * dx + dy * dy);
      
      if (distance < 20) {
        foundNode = node.id;
        break;
      }
    }
    
    if (!foundNode) {
      const foundLink = detectHoveredLink(pos);
      setHoveredLink(foundLink);
    } else {
      setHoveredLink(null);
    }
    
    setHoveredNode(foundNode);
  }, [getMousePos, nodes, nodePositions, draggedNode, detectHoveredLink]);

  const handleMouseDown = useCallback((e) => {
    const pos = getMousePos(e);
    
    for (const node of nodes) {
      const nodePos = nodePositions.get(node.id);
      if (!nodePos) continue;
      
      const dx = pos.x - nodePos.x;
      const dy = pos.y - nodePos.y;
      const distance = Math.sqrt(dx * dx + dy * dy);
      
      if (distance < 20) {
        setDraggedNode(node.id);
        setIsConverged(false);
        break;
      }
    }
  }, [getMousePos, nodes, nodePositions]);

  const handleMouseUp = useCallback(() => {
    if (draggedNode) {
      setDraggedNode(null);
    }
  }, [draggedNode]);

  const handleClick = useCallback((e) => {
    if (hoveredNode && onNodeClick) {
      const node = nodeMap.get(hoveredNode);
      onNodeClick(node);
    } else if (hoveredLink && onLinkClick) {
      const link = linkMap.get(hoveredLink);
      if (link) {
        onLinkClick(link);
      }
    }
  }, [hoveredNode, hoveredLink, nodeMap, linkMap, onNodeClick, onLinkClick]);

  const hashCode = (str) => {
    let hash = 0;
    for (let i = 0; i < str.length; i++) {
      const char = str.charCodeAt(i);
      hash = ((hash << 5) - hash) + char;
      hash = hash & hash;
    }
    return hash;
  };

  const clusters = useMemo(() => {
    const set = new Set();
    nodes.forEach(n => set.add(n.cluster || n.namespace || 'default'));
    return Array.from(set);
  }, [nodes]);

  return (
    <Box sx={{ width: '100%', height: '100%', position: 'relative' }}>
      <Box 
        ref={containerRef}
        sx={{ 
          width: '100%', 
          height: '100%',
          minHeight: 400,
          backgroundColor: '#fafafa',
          borderRadius: 2,
          overflow: 'hidden',
          border: '1px solid #e5e7eb'
        }}
      >
        {isLoading && (
          <Box 
            sx={{ 
              position: 'absolute', 
              top: '50%', 
              left: '50%', 
              transform: 'translate(-50%, -50%)',
              textAlign: 'center'
            }}
          >
            <CircularProgress size={40} />
            <Box sx={{ mt: 2, color: '#6b7280', fontSize: 14 }}>
              计算布局中...
            </Box>
          </Box>
        )}
        
        <canvas
          ref={canvasRef}
          width={dimensions.width}
          height={dimensions.height}
          style={{ 
            cursor: hoveredNode || hoveredLink ? 'pointer' : (draggedNode ? 'grabbing' : 'grab'),
            width: '100%',
            height: '100%'
          }}
          onMouseMove={handleMouseMove}
          onMouseDown={handleMouseDown}
          onMouseUp={handleMouseUp}
          onMouseLeave={handleMouseUp}
          onClick={handleClick}
        />

        {showSimulation && deniedLinks.length > 0 && (
          <Box sx={{ position: 'absolute', top: 12, left: 12, display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Chip
              label={`${deniedLinks.length} 条被拦截流量`}
              size="small"
              sx={{
                backgroundColor: DENIED_COLOR,
                color: 'white',
                fontSize: 11,
                fontWeight: 'bold'
              }}
              icon={<span style={{ fontSize: 14, fontWeight: 'bold' }}>!</span>}
            />
          </Box>
        )}
      </Box>

      <Box sx={{ position: 'absolute', top: 12, right: 12, display: 'flex', flexWrap: 'wrap', gap: 1, maxWidth: 200 }}>
        {clusters.map((cluster, idx) => (
          <Chip
            key={cluster}
            label={cluster.length > 8 ? cluster.substring(0, 8) + '...' : cluster}
            size="small"
            sx={{
              backgroundColor: CLUSTER_COLORS[Math.abs(hashCode(cluster)) % CLUSTER_COLORS.length],
              color: 'white',
              fontSize: 10,
              height: 24
            }}
          />
        ))}
      </Box>

      <Box sx={{ position: 'absolute', bottom: 12, left: 12, display: 'flex', gap: 1, flexWrap: 'wrap' }}>
        <Chip
          label={`${nodes.length} 节点`}
          size="small"
          variant="outlined"
          sx={{ fontSize: 11 }}
        />
        <Chip
          label={`${links.length} 连接`}
          size="small"
          variant="outlined"
          sx={{ fontSize: 11 }}
        />
        {showSimulation && (
          <Chip
            label={`${deniedLinks.length} 被拦截`}
            size="small"
            sx={{ bgcolor: DENIED_COLOR, color: 'white', fontSize: 11 }}
          />
        )}
        {!isConverged && !isLoading && (
          <Chip
            label="布局计算中"
            size="small"
            color="primary"
            sx={{ fontSize: 11 }}
          />
        )}
      </Box>

      {showSimulation && (
        <Box sx={{ position: 'absolute', bottom: 12, right: 12, display: 'flex', flexDirection: 'column', gap: 0.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Box sx={{ width: 12, height: 3, backgroundColor: ALLOWED_COLOR, borderRadius: 1 }} />
            <Typography variant="caption" color="text.secondary">允许的流量</Typography>
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <Box sx={{ width: 12, height: 3, backgroundColor: DENIED_COLOR, borderRadius: 1 }} />
            <Typography variant="caption" color="text.secondary">被拦截的流量</Typography>
          </Box>
        </Box>
      )}
    </Box>
  );
};

export default TopologyGraph;
