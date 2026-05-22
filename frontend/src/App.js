import React, { useState, useEffect } from 'react';
import {
  AppBar,
  Toolbar,
  Typography,
  Box,
  Tab,
  Tabs,
  Container,
  Paper,
  Button,
  Chip,
  Grid,
  Card,
  CardContent,
  CardActions,
  IconButton,
  Tooltip,
  CircularProgress,
  LinearProgress
} from '@mui/material';
import {
  Security as SecurityIcon,
  Visibility as VisibilityIcon,
  PlayArrow as PlayArrowIcon,
  Refresh as RefreshIcon,
  Check as CheckIcon,
  ContentCopy as ContentCopyIcon,
  Download as DownloadIcon,
  Gavel as GavelIcon
} from '@mui/icons-material';
import axios from 'axios';
import TopologyGraph from './components/TopologyGraph';
import PolicySimulationPanel from './components/PolicySimulationPanel';
import YAML from 'yaml';

const App = () => {
  const [tabValue, setTabValue] = useState(0);
  const [topology, setTopology] = useState({ nodes: [], links: [] });
  const [policies, setPolicies] = useState([]);
  const [selectedNode, setSelectedNode] = useState(null);
  const [selectedPolicy, setSelectedPolicy] = useState(null);
  const [isGenerating, setIsGenerating] = useState(false);
  const [isLoadingTopology, setIsLoadingTopology] = useState(false);
  const [status, setStatus] = useState(null);
  const [notification, setNotification] = useState(null);
  const [simulationMode, setSimulationMode] = useState(false);
  const [deniedLinks, setDeniedLinks] = useState([]);
  const [simulationReport, setSimulationReport] = useState(null);

  useEffect(() => {
    fetchStatus();
    fetchTopology();
    const interval = setInterval(fetchStatus, 5000);
    return () => clearInterval(interval);
  }, []);

  const fetchStatus = async () => {
    try {
      const response = await axios.get('/api/v1/status');
      setStatus(response.data);
    } catch (err) {
      console.error('Failed to fetch status:', err);
    }
  };

  const fetchTopology = async () => {
    setIsLoadingTopology(true);
    try {
      const response = await axios.get('/api/v1/topology');
      setTopology(response.data);
    } catch (err) {
      console.error('Failed to fetch topology:', err);
    } finally {
      setIsLoadingTopology(false);
    }
  };

  const generatePolicies = async () => {
    setIsGenerating(true);
    try {
      const response = await axios.post('/api/v1/policies/generate');
      setPolicies(response.data);
      showNotification('策略生成成功', 'success');
    } catch (err) {
      console.error('Failed to generate policies:', err);
      showNotification('策略生成失败', 'error');
    } finally {
      setIsGenerating(false);
    }
  };

  const applyPolicy = async (policyId) => {
    try {
      await axios.post('/api/v1/policies/apply', { policyId });
      showNotification('策略已应用', 'success');
    } catch (err) {
      console.error('Failed to apply policy:', err);
      showNotification('策略应用失败', 'error');
    }
  };

  const copyYaml = (yaml) => {
    navigator.clipboard.writeText(yaml);
    showNotification('YAML 已复制到剪贴板', 'success');
  };

  const downloadYaml = (policy) => {
    const blob = new Blob([policy.yaml], { type: 'text/yaml' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${policy.name}.yaml`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const showNotification = (message, type) => {
    setNotification({ message, type });
    setTimeout(() => setNotification(null), 3000);
  };

  const getConfidenceColor = (confidence) => {
    if (confidence >= 0.8) return 'success';
    if (confidence >= 0.6) return 'warning';
    return 'error';
  };

  const handleSimulationComplete = (report) => {
    setSimulationReport(report);
    const denied = report.deniedFlowDetails?.map(detail => ({
      srcIp: detail.flow?.srcIp || detail.flow?.src_ip,
      dstIp: detail.flow?.dstIp || detail.flow?.dst_ip,
      severity: detail.severity
    })) || [];
    setDeniedLinks(denied);
    setSimulationMode(true);
    showNotification(`模拟完成，检测到 ${denied.length} 条被拦截流量`, denied.length > 0 ? 'warning' : 'success');
  };

  const handleApplySuggestion = (suggestion) => {
    if (suggestion.suggestedYaml) {
      const policyName = suggestion.title.replace(/[^a-zA-Z0-9-]/g, '-').toLowerCase();
      const newPolicy = {
        id: `suggestion-${Date.now()}`,
        name: policyName,
        namespace: 'default',
        yaml: suggestion.suggestedYaml,
        confidence: 0.85,
        createdAt: new Date().toISOString(),
        flowCount: 0,
        policyType: 'Ingress'
      };
      setPolicies(prev => [...prev, newPolicy]);
      showNotification('建议已添加到策略列表', 'success');
    }
  };

  const toggleSimulationMode = () => {
    setSimulationMode(!simulationMode);
    if (simulationMode) {
      setDeniedLinks([]);
      setSimulationReport(null);
    }
  };

  return (
    <Box sx={{ flexGrow: 1, minHeight: '100vh', bgcolor: '#f5f5f5' }}>
      <AppBar position="static" sx={{ bgcolor: '#1a237e' }}>
        <Toolbar>
          <SecurityIcon sx={{ mr: 2 }} />
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            零信任网络策略生成器
          </Typography>
          {status && (
            <Box sx={{ display: 'flex', gap: 2, mr: 2 }}>
              <Chip
                label={`流量: ${status.flowCount}`}
                size="small"
                color="primary"
                variant="outlined"
                sx={{ borderColor: 'rgba(255,255,255,0.5)', color: 'white' }}
              />
              <Chip
                label={`策略: ${status.policyCount}`}
                size="small"
                color="primary"
                variant="outlined"
                sx={{ borderColor: 'rgba(255,255,255,0.5)', color: 'white' }}
              />
            </Box>
          )}
          <Button
            color="inherit"
            startIcon={<RefreshIcon />}
            onClick={fetchTopology}
            sx={{ mr: 1 }}
          >
            刷新
          </Button>
        </Toolbar>
      </AppBar>

      <Box sx={{ bgcolor: 'white', borderBottom: 1, borderColor: 'divider' }}>
        <Tabs
          value={tabValue}
          onChange={(e, v) => setTabValue(v)}
          sx={{ px: 2 }}
        >
          <Tab label="流量拓扑" />
          <Tab label="策略管理" />
        </Tabs>
      </Box>

      {notification && (
        <Box
          sx={{
            position: 'fixed',
            top: 80,
            right: 20,
            zIndex: 9999,
            bgcolor: notification.type === 'success' ? '#4caf50' : notification.type === 'warning' ? '#f59e0b' : '#f44336',
            color: 'white',
            px: 3,
            py: 1.5,
            borderRadius: 1,
            boxShadow: 3
          }}
        >
          {notification.message}
        </Box>
      )}

      <Container maxWidth="xl" sx={{ mt: 3, pb: 4 }}>
        {tabValue === 0 && (
          <Box>
            <Box sx={{ mb: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <Typography variant="h5">流量拓扑图</Typography>
              <Box sx={{ display: 'flex', gap: 1 }}>
                <Button
                  variant={simulationMode ? 'contained' : 'outlined'}
                  color={simulationMode ? 'error' : 'primary'}
                  onClick={toggleSimulationMode}
                  startIcon={<GavelIcon />}
                  disabled={!simulationReport && !simulationMode}
                >
                  {simulationMode ? '退出模拟模式' : '模拟模式'}
                </Button>
                <Button
                  variant="contained"
                  onClick={generatePolicies}
                  disabled={isGenerating}
                  startIcon={isGenerating ? <CircularProgress size={20} /> : <PlayArrowIcon />}
                >
                  {isGenerating ? '生成中...' : '生成策略'}
                </Button>
              </Box>
            </Box>
            
            <Paper sx={{ height: 'calc(100vh - 280px)', position: 'relative' }}>
              {isLoadingTopology && (
                <Box
                  sx={{
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    right: 0,
                    zIndex: 10
                  }}
                >
                  <LinearProgress />
                </Box>
              )}
              <TopologyGraph
                nodes={topology.nodes || []}
                links={topology.links || []}
                deniedLinks={deniedLinks}
                showSimulation={simulationMode}
                onNodeClick={setSelectedNode}
              />
            </Paper>

            {selectedNode && (
              <Paper sx={{ mt: 2, p: 2 }}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <Box>
                    <Typography variant="h6">{selectedNode.name}</Typography>
                    <Typography variant="body2" color="text.secondary">
                      {selectedNode.type} | {selectedNode.ip} | {selectedNode.namespace}
                    </Typography>
                  </Box>
                  <Button
                    variant="contained"
                    size="small"
                    onClick={generatePolicies}
                    startIcon={<PlayArrowIcon />}
                  >
                    为此节点生成策略
                  </Button>
                </Box>
              </Paper>
            )}
          </Box>
        )}

        {tabValue === 1 && (
          <Box>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 3 }}>
              <Typography variant="h5">生成的网络策略</Typography>
              <Button
                variant="contained"
                onClick={generatePolicies}
                disabled={isGenerating}
                startIcon={isGenerating ? <CircularProgress size={20} /> : <PlayArrowIcon />}
              >
                {isGenerating ? '生成中...' : '重新生成策略'}
              </Button>
            </Box>

            <Grid container spacing={3}>
              <Grid item xs={12} md={8}>
                {policies.length === 0 ? (
                  <Paper sx={{ p: 4, textAlign: 'center' }}>
                    <Typography variant="h6" color="text.secondary" gutterBottom>
                      暂无生成的策略
                    </Typography>
                    <Typography variant="body2" color="text.secondary" paragraph>
                      点击"重新生成策略"按钮，基于当前收集的流量生成网络策略
                    </Typography>
                    <Button
                      variant="contained"
                      onClick={generatePolicies}
                      disabled={isGenerating}
                      startIcon={<PlayArrowIcon />}
                    >
                      生成策略
                    </Button>
                  </Paper>
                ) : (
                  <Grid container spacing={3}>
                    {policies.map((policy) => (
                      <Grid item xs={12} lg={6} key={policy.id}>
                        <Card sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
                          <CardContent sx={{ flexGrow: 1 }}>
                            <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 2 }}>
                              <Typography variant="h6" component="div">
                                {policy.name}
                              </Typography>
                              <Chip
                                label={policy.policyType}
                                size="small"
                                color={policy.policyType === 'Ingress' ? 'primary' : 'secondary'}
                              />
                            </Box>
                            <Typography variant="body2" color="text.secondary" gutterBottom>
                              命名空间: {policy.namespace}
                            </Typography>
                            <Box sx={{ display: 'flex', gap: 1, mb: 2, flexWrap: 'wrap' }}>
                              <Chip
                                label={`置信度: ${Math.round(policy.confidence * 100)}%`}
                                size="small"
                                color={getConfidenceColor(policy.confidence)}
                                variant="outlined"
                              />
                              <Chip
                                label={`${policy.flowCount} 流量`}
                                size="small"
                                variant="outlined"
                              />
                            </Box>
                            <Box
                              sx={{
                                bgcolor: '#f5f5f5',
                                p: 1.5,
                                borderRadius: 1,
                                maxHeight: 180,
                                overflow: 'auto',
                                fontSize: 12,
                                fontFamily: 'monospace'
                              }}
                            >
                              <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
                                {policy.yaml?.substring(0, 300)}...
                              </pre>
                            </Box>
                          </CardContent>
                          <CardActions>
                            <Tooltip title="查看详情">
                              <IconButton
                                size="small"
                                onClick={() => setSelectedPolicy(policy)}
                              >
                                <VisibilityIcon />
                              </IconButton>
                            </Tooltip>
                            <Tooltip title="复制 YAML">
                              <IconButton
                                size="small"
                                onClick={() => copyYaml(policy.yaml)}
                              >
                                <ContentCopyIcon />
                              </IconButton>
                            </Tooltip>
                            <Tooltip title="下载 YAML">
                              <IconButton
                                size="small"
                                onClick={() => downloadYaml(policy)}
                              >
                                <DownloadIcon />
                              </IconButton>
                            </Tooltip>
                            <Box sx={{ flexGrow: 1 }} />
                            <Button
                              size="small"
                              variant="contained"
                              color="success"
                              startIcon={<CheckIcon />}
                              onClick={() => applyPolicy(policy.id)}
                            >
                              应用
                            </Button>
                          </CardActions>
                        </Card>
                      </Grid>
                    ))}
                  </Grid>
                )}
              </Grid>

              <Grid item xs={12} md={4}>
                <PolicySimulationPanel
                  policies={policies}
                  onSimulationComplete={handleSimulationComplete}
                  onApplySuggestion={handleApplySuggestion}
                />
              </Grid>
            </Grid>
          </Box>
        )}
      </Container>

      {selectedPolicy && (
        <Paper
          sx={{
            position: 'fixed',
            right: 0,
            top: 64,
            bottom: 0,
            width: 500,
            zIndex: 1000,
            display: 'flex',
            flexDirection: 'column'
          }}
        >
          <Box sx={{ p: 2, borderBottom: 1, borderColor: 'divider' }}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <Typography variant="h6">{selectedPolicy.name}</Typography>
              <Button size="small" onClick={() => setSelectedPolicy(null)}>
                关闭
              </Button>
            </Box>
          </Box>
          <Box sx={{ flexGrow: 1, overflow: 'auto', p: 2 }}>
            <Box
              sx={{
                bgcolor: '#1e1e1e',
                color: '#d4d4d4',
                p: 2,
                borderRadius: 1,
                fontSize: 13,
                fontFamily: 'Consolas, monospace'
              }}
            >
              <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
                {selectedPolicy.yaml}
              </pre>
            </Box>
          </Box>
          <Box sx={{ p: 2, borderTop: 1, borderColor: 'divider' }}>
            <Button
              fullWidth
              variant="contained"
              color="success"
              startIcon={<CheckIcon />}
              onClick={() => {
                applyPolicy(selectedPolicy.id);
                setSelectedPolicy(null);
              }}
            >
              应用此策略
            </Button>
          </Box>
        </Paper>
      )}
    </Box>
  );
};

export default App;
