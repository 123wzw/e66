import React, { useState } from 'react';
import {
  Box,
  Paper,
  Typography,
  Button,
  Chip,
  LinearProgress,
  Accordion,
  AccordionSummary,
  AccordionDetails,
  List,
  ListItem,
  ListItemIcon,
  ListItemText,
  Divider,
  Alert,
  Tooltip
} from '@mui/material';
import {
  ExpandMore as ExpandMoreIcon,
  Warning as WarningIcon,
  Error as ErrorIcon,
  Info as InfoIcon,
  CheckCircle as CheckCircleIcon,
  PlayArrow as PlayArrowIcon,
  Gavel as GavelIcon,
  Lightbulb as LightbulbIcon,
  Block as BlockIcon
} from '@mui/icons-material';
import axios from 'axios';

const getSeverityColor = (severity) => {
  switch (severity) {
    case 'critical':
      return { bg: '#fee2e2', border: '#ef4444', icon: <ErrorIcon sx={{ color: '#ef4444' }} /> };
    case 'high':
      return { bg: '#fef3c7', border: '#f59e0b', icon: <WarningIcon sx={{ color: '#f59e0b' }} /> };
    case 'medium':
      return { bg: '#dbeafe', border: '#3b82f6', icon: <InfoIcon sx={{ color: '#3b82f6' }} /> };
    case 'low':
      return { bg: '#f3f4f6', border: '#6b7280', icon: <InfoIcon sx={{ color: '#6b7280' }} /> };
    default:
      return { bg: '#f3f4f6', border: '#6b7280', icon: <InfoIcon /> };
  }
};

const getConflictTypeIcon = (type) => {
  switch (type) {
    case 'OVERLAP':
      return <WarningIcon />;
    case 'CONTRADICT':
      return <ErrorIcon />;
    case 'SHADOW':
      return <BlockIcon />;
    case 'REDUNDANT':
      return <InfoIcon />;
    default:
      return <InfoIcon />;
  }
};

const PolicySimulationPanel = ({ policies, onSimulationComplete, onApplySuggestion }) => {
  const [isSimulating, setIsSimulating] = useState(false);
  const [simulationReport, setSimulationReport] = useState(null);
  const [expandedSection, setExpandedSection] = useState('denied');

  const runSimulation = async () => {
    setIsSimulating(true);
    try {
      const policyYamls = policies.map(p => p.yaml).filter(Boolean);
      const response = await axios.post('/api/v1/policies/simulate', {
        policyYamls: policyYamls
      });
      setSimulationReport(response.data);
      if (onSimulationComplete) {
        onSimulationComplete(response.data);
      }
    } catch (err) {
      console.error('Simulation failed:', err);
    } finally {
      setIsSimulating(false);
    }
  };

  const getRiskLevel = (score) => {
    if (score >= 50) return { level: '高风险', color: '#ef4444' };
    if (score >= 25) return { level: '中风险', color: '#f59e0b' };
    return { level: '低风险', color: '#10b981' };
  };

  return (
    <Paper sx={{ p: 0, overflow: 'hidden' }}>
      <Box sx={{ p: 3, bgcolor: '#1a237e', color: 'white' }}>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <GavelIcon />
            <Typography variant="h6">策略模拟与冲突检测</Typography>
          </Box>
          <Button
            variant="contained"
            size="small"
            startIcon={isSimulating ? <LinearProgress size={20} color="inherit" /> : <PlayArrowIcon />}
            onClick={runSimulation}
            disabled={isSimulating || policies.length === 0}
            sx={{ bgcolor: 'white', color: '#1a237e', '&:hover': { bgcolor: '#f5f5f5' } }}
          >
            {isSimulating ? '模拟中...' : '运行模拟'}
          </Button>
        </Box>

        {simulationReport && (
          <Box sx={{ display: 'flex', gap: 3, flexWrap: 'wrap' }}>
            <Box>
              <Typography variant="caption" sx={{ opacity: 0.8 }}>总流量</Typography>
              <Typography variant="h5">{simulationReport.totalFlows}</Typography>
            </Box>
            <Box>
              <Typography variant="caption" sx={{ opacity: 0.8 }}>允许</Typography>
              <Typography variant="h5" sx={{ color: '#86efac' }}>{simulationReport.allowedFlows}</Typography>
            </Box>
            <Box>
              <Typography variant="caption" sx={{ opacity: 0.8 }}>被拦截</Typography>
              <Typography variant="h5" sx={{ color: '#fca5a5' }}>{simulationReport.deniedFlows}</Typography>
            </Box>
            <Box>
              <Typography variant="caption" sx={{ opacity: 0.8 }}>风险评分</Typography>
              <Typography variant="h5" sx={{ color: getRiskLevel(simulationReport.riskScore).color }}>
                {simulationReport.riskScore.toFixed(1)}%
              </Typography>
              <Chip
                label={getRiskLevel(simulationReport.riskScore).level}
                size="small"
                sx={{
                  bgcolor: getRiskLevel(simulationReport.riskScore).color,
                  color: 'white',
                  fontSize: 10,
                  height: 20,
                  mt: 0.5
                }}
              />
            </Box>
          </Box>
        )}
      </Box>

      {!simulationReport ? (
        <Box sx={{ p: 4, textAlign: 'center' }}>
          <InfoIcon sx={{ fontSize: 48, color: '#9ca3af', mb: 2 }} />
          <Typography color="text.secondary">
            点击"运行模拟"按钮检测策略冲突和误拦截风险
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
            将基于历史流量数据进行模拟验证
          </Typography>
        </Box>
      ) : (
        <Box sx={{ maxHeight: 500, overflow: 'auto' }}>
          {simulationReport.deniedFlowDetails?.length > 0 && (
            <Accordion
              expanded={expandedSection === 'denied'}
              onChange={() => setExpandedSection(expandedSection === 'denied' ? '' : 'denied')}
            >
              <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                  <BlockIcon sx={{ color: '#ef4444' }} />
                  <Typography fontWeight="bold">被拦截的流量</Typography>
                  <Chip
                    label={`${simulationReport.deniedFlowDetails.length} 条`}
                    size="small"
                    color="error"
                    sx={{ height: 20, fontSize: 10 }}
                  />
                </Box>
              </AccordionSummary>
              <AccordionDetails sx={{ p: 0 }}>
                <List disablePadding>
                  {simulationReport.deniedFlowDetails.slice(0, 10).map((detail, idx) => {
                    const severity = getSeverityColor(detail.severity);
                    return (
                      <React.Fragment key={idx}>
                        {idx > 0 && <Divider />}
                        <ListItem
                          sx={{
                            bgcolor: severity.bg,
                            borderLeft: `3px solid ${severity.border}`,
                            py: 1.5
                          }}
                        >
                          <ListItemIcon>{severity.icon}</ListItemIcon>
                          <ListItemText
                            primary={
                              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                                <Typography variant="body2" fontWeight="bold">
                                  {detail.flow?.srcIp || detail.flow?.src_ip} → {detail.flow?.dstIp || detail.flow?.dst_ip}
                                </Typography>
                                <Chip
                                  label={detail.severity}
                                  size="small"
                                  sx={{
                                    bgcolor: severity.border,
                                    color: 'white',
                                    fontSize: 10,
                                    height: 18
                                  }}
                                />
                              </Box>
                            }
                            secondary={
                              <Box>
                                <Typography variant="caption">
                                  端口: {detail.flow?.dstPort || detail.flow?.dst_port} | 
                                  协议: {detail.flow?.proto || detail.flow?.protocol} | 
                                  计数: {detail.flow?.count || 1}
                                </Typography>
                                <Typography variant="caption" display="block" color="text.secondary">
                                  {detail.reason}
                                </Typography>
                              </Box>
                            }
                          />
                        </ListItem>
                      </React.Fragment>
                    );
                  })}
                  {simulationReport.deniedFlowDetails.length > 10 && (
                    <ListItem>
                      <ListItemText
                        secondary={
                          <Typography variant="caption" color="text.secondary">
                            还有 {simulationReport.deniedFlowDetails.length - 10} 条被拦截的流量...
                          </Typography>
                        }
                      />
                    </ListItem>
                  )}
                </List>
              </AccordionDetails>
            </Accordion>
          )}

          {simulationReport.conflicts?.length > 0 && (
            <Accordion
              expanded={expandedSection === 'conflicts'}
              onChange={() => setExpandedSection(expandedSection === 'conflicts' ? '' : 'conflicts')}
            >
              <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                  <WarningIcon sx={{ color: '#f59e0b' }} />
                  <Typography fontWeight="bold">策略冲突</Typography>
                  <Chip
                    label={`${simulationReport.conflicts.length} 个`}
                    size="small"
                    color="warning"
                    sx={{ height: 20, fontSize: 10 }}
                  />
                </Box>
              </AccordionSummary>
              <AccordionDetails sx={{ p: 0 }}>
                <List disablePadding>
                  {simulationReport.conflicts.map((conflict, idx) => {
                    const severity = getSeverityColor(conflict.severity);
                    return (
                      <React.Fragment key={idx}>
                        {idx > 0 && <Divider />}
                        <ListItem
                          sx={{
                            bgcolor: severity.bg,
                            borderLeft: `3px solid ${severity.border}`,
                            py: 1.5
                          }}
                        >
                          <ListItemIcon>{getConflictTypeIcon(conflict.type)}</ListItemIcon>
                          <ListItemText
                            primary={
                              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                                <Typography variant="body2" fontWeight="bold">
                                  {conflict.type}
                                </Typography>
                                <Chip
                                  label={conflict.severity}
                                  size="small"
                                  sx={{
                                    bgcolor: severity.border,
                                    color: 'white',
                                    fontSize: 10,
                                    height: 18
                                  }}
                                />
                              </Box>
                            }
                            secondary={
                              <Box>
                                <Typography variant="body2" display="block">
                                  {conflict.policyA}
                                  {conflict.policyB && ` ↔ ${conflict.policyB}`}
                                </Typography>
                                <Typography variant="caption" display="block" color="text.secondary">
                                  {conflict.description}
                                </Typography>
                                <Typography variant="caption" display="block" sx={{ color: '#059669', mt: 0.5 }}>
                                  💡 {conflict.recommendation}
                                </Typography>
                              </Box>
                            }
                          />
                        </ListItem>
                      </React.Fragment>
                    );
                  })}
                </List>
              </AccordionDetails>
            </Accordion>
          )}

          {simulationReport.suggestions?.length > 0 && (
            <Accordion
              expanded={expandedSection === 'suggestions'}
              onChange={() => setExpandedSection(expandedSection === 'suggestions' ? '' : 'suggestions')}
            >
              <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                  <LightbulbIcon sx={{ color: '#f59e0b' }} />
                  <Typography fontWeight="bold">修改建议</Typography>
                  <Chip
                    label={`${simulationReport.suggestions.length} 条`}
                    size="small"
                    sx={{ bgcolor: '#fef3c7', color: '#92400e', height: 20, fontSize: 10 }}
                  />
                </Box>
              </AccordionSummary>
              <AccordionDetails sx={{ p: 0 }}>
                <List disablePadding>
                  {simulationReport.suggestions.map((suggestion, idx) => {
                    const severity = getSeverityColor(suggestion.severity);
                    return (
                      <React.Fragment key={idx}>
                        {idx > 0 && <Divider />}
                        <ListItem
                          sx={{
                            bgcolor: severity.bg,
                            borderLeft: `3px solid ${severity.border}`,
                            py: 1.5
                          }}
                          secondaryAction={
                            <Tooltip title="应用此建议">
                              <Button
                                size="small"
                                variant="outlined"
                                onClick={() => onApplySuggestion?.(suggestion)}
                                sx={{ fontSize: 10, py: 0.5 }}
                              >
                                应用
                              </Button>
                            </Tooltip>
                          }
                        >
                          <ListItemIcon>
                            <LightbulbIcon sx={{ color: '#f59e0b' }} />
                          </ListItemIcon>
                          <ListItemText
                            primary={
                              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                                <Typography variant="body2" fontWeight="bold">
                                  {suggestion.title}
                                </Typography>
                                <Chip
                                  label={suggestion.type}
                                  size="small"
                                  variant="outlined"
                                  sx={{ fontSize: 10, height: 18 }}
                                />
                              </Box>
                            }
                            secondary={
                              <Box>
                                <Typography variant="caption" display="block">
                                  {suggestion.description}
                                </Typography>
                                {suggestion.suggestedYaml && (
                                  <Box
                                    sx={{
                                      mt: 1,
                                      p: 1,
                                      bgcolor: '#f5f5f5',
                                      borderRadius: 1,
                                      fontSize: 10,
                                      fontFamily: 'monospace',
                                      maxHeight: 100,
                                      overflow: 'auto'
                                    }}
                                  >
                                    <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
                                      {suggestion.suggestedYaml.substring(0, 200)}
                                      {suggestion.suggestedYaml.length > 200 && '...'}
                                    </pre>
                                  </Box>
                                )}
                              </Box>
                            }
                          />
                        </ListItem>
                      </React.Fragment>
                    );
                  })}
                </List>
              </AccordionDetails>
            </Accordion>
          )}

          {simulationReport.deniedFlowDetails?.length === 0 && 
           simulationReport.conflicts?.length === 0 && 
           simulationReport.suggestions?.length === 0 && (
            <Box sx={{ p: 4, textAlign: 'center' }}>
              <CheckCircleIcon sx={{ fontSize: 48, color: '#10b981', mb: 2 }} />
              <Typography color="success.main" fontWeight="bold">
                模拟通过！
              </Typography>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
                未检测到策略冲突或误拦截风险，可以安全应用策略
              </Typography>
            </Box>
          )}
        </Box>
      )}
    </Paper>
  );
};

export default PolicySimulationPanel;
