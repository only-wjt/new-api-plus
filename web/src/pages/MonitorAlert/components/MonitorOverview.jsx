/*
Copyright (C) 2025 QuantumNous
*/

import React, { useEffect, useRef, useState } from 'react';
import { Card, Row, Col, Typography, Button, Space, Spin, Empty, Tag } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { RefreshCw, Cpu, MemoryStick, HardDrive, Server } from 'lucide-react';
import { API, showError } from '../../../helpers';

const { Text, Title } = Typography;

const REFRESH_INTERVAL_MS = 5 * 60 * 1000; // 5 分钟

function getColorByValue(v, warning = 70, danger = 85) {
  if (v >= danger) return '#f5222d';
  if (v >= warning) return '#faad14';
  return '#52c41a';
}

function StatCard({ title, value, suffix, icon, color, sub }) {
  return (
    <Card style={{ height: '100%' }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
        <div
          style={{
            width: 40,
            height: 40,
            borderRadius: 8,
            background: color + '20',
            color,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          {icon}
        </div>
        <div style={{ flex: 1 }}>
          <Text type='secondary' size='small'>
            {title}
          </Text>
          <div style={{ fontSize: 22, fontWeight: 600, color }}>
            {value}
            {suffix && <span style={{ fontSize: 14, marginLeft: 4 }}>{suffix}</span>}
          </div>
          {sub && (
            <Text type='tertiary' size='small'>
              {sub}
            </Text>
          )}
        </div>
      </div>
    </Card>
  );
}

// 简易折线图（不依赖外部库）
function MiniLineChart({ data, getY, color, height = 100, label, formatY }) {
  if (!data || data.length === 0) {
    return (
      <div style={{ height, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Empty description='暂无数据' />
      </div>
    );
  }

  const ys = data.map(getY);
  const maxY = Math.max(...ys, 1);
  const minY = 0;
  const w = 600;
  const h = height;
  const padding = { top: 10, right: 10, bottom: 20, left: 30 };
  const innerW = w - padding.left - padding.right;
  const innerH = h - padding.top - padding.bottom;

  const xStep = data.length > 1 ? innerW / (data.length - 1) : innerW;

  const points = ys
    .map((y, i) => {
      const px = padding.left + i * xStep;
      const py = padding.top + innerH - ((y - minY) / (maxY - minY || 1)) * innerH;
      return `${px},${py}`;
    })
    .join(' ');

  return (
    <div style={{ position: 'relative', width: '100%', overflowX: 'auto' }}>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio='xMidYMid meet' width='100%' height={h}>
        {/* 网格线 */}
        {[0, 0.25, 0.5, 0.75, 1].map((p) => {
          const y = padding.top + innerH * p;
          return <line key={p} x1={padding.left} y1={y} x2={w - padding.right} y2={y} stroke='#eee' />;
        })}
        {/* 折线 */}
        <polyline points={points} fill='none' stroke={color} strokeWidth={2} />
        {/* 填充区域 */}
        <polygon
          points={`${padding.left},${padding.top + innerH} ${points} ${w - padding.right},${
            padding.top + innerH
          }`}
          fill={color}
          opacity={0.1}
        />
        {/* Y轴刻度 */}
        <text x={5} y={padding.top + 4} fontSize={10} fill='#999'>
          {formatY ? formatY(maxY) : maxY.toFixed(0)}
        </text>
        <text x={5} y={padding.top + innerH} fontSize={10} fill='#999'>
          {formatY ? formatY(0) : '0'}
        </text>
      </svg>
      {label && (
        <Text type='tertiary' size='small'>
          {label}
        </Text>
      )}
    </div>
  );
}

// 多折线图（用于系统资源）
function MultiLineChart({ data, lines, height = 200 }) {
  if (!data || data.length === 0) {
    return (
      <div style={{ height, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Empty description='暂无数据' />
      </div>
    );
  }

  const w = 600;
  const h = height;
  const padding = { top: 20, right: 10, bottom: 30, left: 35 };
  const innerW = w - padding.left - padding.right;
  const innerH = h - padding.top - padding.bottom;

  const xStep = data.length > 1 ? innerW / (data.length - 1) : innerW;
  const maxY = 100;

  const formatTime = (ts) => {
    const d = new Date(ts * 1000);
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
  };

  return (
    <div style={{ width: '100%', overflowX: 'auto' }}>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio='xMidYMid meet' width='100%' height={h}>
        {[0, 25, 50, 75, 100].map((p) => {
          const y = padding.top + innerH * (1 - p / 100);
          return (
            <g key={p}>
              <line x1={padding.left} y1={y} x2={w - padding.right} y2={y} stroke='#eee' />
              <text x={5} y={y + 4} fontSize={10} fill='#999'>
                {p}%
              </text>
            </g>
          );
        })}
        {lines.map((line, lineIdx) => {
          const points = data
            .map((d, i) => {
              const px = padding.left + i * xStep;
              const py = padding.top + innerH - (line.getY(d) / maxY) * innerH;
              return `${px},${py}`;
            })
            .join(' ');
          return (
            <polyline
              key={lineIdx}
              points={points}
              fill='none'
              stroke={line.color}
              strokeWidth={2}
            />
          );
        })}
        {/* X轴刻度（首末） */}
        {data.length > 0 && (
          <>
            <text x={padding.left} y={h - 5} fontSize={10} fill='#999'>
              {formatTime(data[0].time)}
            </text>
            <text x={w - padding.right - 30} y={h - 5} fontSize={10} fill='#999'>
              {formatTime(data[data.length - 1].time)}
            </text>
          </>
        )}
      </svg>
      <Space style={{ marginTop: 8 }}>
        {lines.map((line) => (
          <Space key={line.label} spacing={4}>
            <span
              style={{
                display: 'inline-block',
                width: 12,
                height: 3,
                background: line.color,
              }}
            />
            <Text size='small'>{line.label}</Text>
          </Space>
        ))}
      </Space>
    </div>
  );
}

// 柱状图（用于请求量）
function BarChart({ data, getY, color, height = 200, formatLabel }) {
  if (!data || data.length === 0) {
    return (
      <div style={{ height, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
        <Empty description='暂无数据' />
      </div>
    );
  }

  const w = 600;
  const h = height;
  const padding = { top: 20, right: 10, bottom: 30, left: 40 };
  const innerW = w - padding.left - padding.right;
  const innerH = h - padding.top - padding.bottom;

  const ys = data.map(getY);
  const maxY = Math.max(...ys, 1);
  const barW = innerW / data.length - 2;

  return (
    <div style={{ width: '100%', overflowX: 'auto' }}>
      <svg viewBox={`0 0 ${w} ${h}`} preserveAspectRatio='xMidYMid meet' width='100%' height={h}>
        {[0, 0.5, 1].map((p) => {
          const y = padding.top + innerH * (1 - p);
          return (
            <g key={p}>
              <line x1={padding.left} y1={y} x2={w - padding.right} y2={y} stroke='#eee' />
              <text x={5} y={y + 4} fontSize={10} fill='#999'>
                {(maxY * p).toFixed(0)}
              </text>
            </g>
          );
        })}
        {data.map((d, i) => {
          const v = getY(d);
          const barH = (v / maxY) * innerH;
          const px = padding.left + i * (innerW / data.length) + 1;
          const py = padding.top + innerH - barH;
          return (
            <rect
              key={i}
              x={px}
              y={py}
              width={barW}
              height={barH}
              fill={color}
              opacity={0.8}
            >
              <title>
                {formatLabel ? formatLabel(d) : d.hour}: {v}
              </title>
            </rect>
          );
        })}
        {/* X轴稀疏刻度 */}
        {data.length > 0 && (
          <>
            <text x={padding.left} y={h - 5} fontSize={10} fill='#999'>
              {formatLabel ? formatLabel(data[0]) : data[0].hour}
            </text>
            <text x={w - padding.right - 30} y={h - 5} fontSize={10} fill='#999'>
              {formatLabel ? formatLabel(data[data.length - 1]) : data[data.length - 1].hour}
            </text>
          </>
        )}
      </svg>
    </div>
  );
}

export default function MonitorOverview() {
  const { t } = useTranslation();
  const [data, setData] = useState(null);
  const [alertStats, setAlertStats] = useState(null);
  const [loading, setLoading] = useState(false);
  const [lastRefresh, setLastRefresh] = useState(null);
  const timerRef = useRef(null);

  const fetchData = async () => {
    setLoading(true);
    try {
      const [overviewRes, alertStatsRes] = await Promise.all([
        API.get('/api/monitor_alert/overview'),
        API.get('/api/monitor_alert/alert_stats?period=7d'),
      ]);
      if (overviewRes.data.success) {
        setData(overviewRes.data.data);
        setLastRefresh(new Date());
      } else {
        showError(overviewRes.data.message || t('加载失败'));
      }
      if (alertStatsRes.data.success) {
        setAlertStats(alertStatsRes.data.data);
      }
    } catch (e) {
      showError(t('加载失败'));
    }
    setLoading(false);
  };

  useEffect(() => {
    fetchData();
    timerRef.current = setInterval(fetchData, REFRESH_INTERVAL_MS);
    return () => {
      if (timerRef.current) clearInterval(timerRef.current);
    };
  }, []);

  if (!data) {
    return (
      <div style={{ padding: 40, textAlign: 'center' }}>
        <Spin size='large' />
      </div>
    );
  }

  const { system, business, request_trend, system_trend } = data;

  return (
    <div style={{ padding: '12px 0' }}>
      <Space style={{ marginBottom: 16, justifyContent: 'space-between', width: '100%' }}>
        <Text type='tertiary' size='small'>
          {t('每 5 分钟自动刷新')}
          {lastRefresh && ` · ${t('上次刷新')}: ${lastRefresh.toLocaleTimeString('zh-CN', { hour12: false })}`}
        </Text>
        <Button icon={<RefreshCw size={14} />} onClick={fetchData} loading={loading}>
          {t('立即刷新')}
        </Button>
      </Space>

      {/* 系统资源卡片 */}
      <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={6}>
          <StatCard
            title={t('CPU 使用率')}
            value={system.cpu.toFixed(1)}
            suffix='%'
            icon={<Cpu size={20} />}
            color={getColorByValue(system.cpu)}
          />
        </Col>
        <Col xs={12} sm={6}>
          <StatCard
            title={t('内存使用率')}
            value={system.memory.toFixed(1)}
            suffix='%'
            icon={<MemoryStick size={20} />}
            color={getColorByValue(system.memory)}
          />
        </Col>
        <Col xs={12} sm={6}>
          <StatCard
            title={t('磁盘使用率')}
            value={system.disk.toFixed(1)}
            suffix='%'
            icon={<HardDrive size={20} />}
            color={getColorByValue(system.disk)}
          />
        </Col>
      </Row>

      {/* 业务指标卡片 */}
      <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
        <Col xs={12} sm={8} lg={4}>
          <StatCard
            title={t('今日请求')}
            value={business.requests_today.toLocaleString()}
            color='#1890ff'
            icon={<Server size={20} />}
          />
        </Col>
        <Col xs={12} sm={8} lg={4}>
          <StatCard
            title={t('今日消耗额度')}
            value={business.total_quota ? business.total_quota.toLocaleString() : '0'}
            color='#1890ff'
            icon={<Server size={20} />}
          />
        </Col>
        <Col xs={12} sm={8} lg={4}>
          <StatCard
            title={t('平均响应延迟')}
            value={business.avg_latency ? business.avg_latency.toFixed(0) : '0'}
            suffix='ms'
            color={business.avg_latency > 3000 ? '#f5222d' : business.avg_latency > 1500 ? '#faad14' : '#52c41a'}
            icon={<Server size={20} />}
          />
        </Col>
        <Col xs={12} sm={8} lg={4}>
          <StatCard
            title={t('成功率')}
            value={business.success_rate.toFixed(1)}
            suffix='%'
            color={business.success_rate >= 95 ? '#52c41a' : business.success_rate >= 80 ? '#faad14' : '#f5222d'}
            icon={<Server size={20} />}
          />
        </Col>
        <Col xs={12} sm={8} lg={4}>
          <StatCard
            title={t('今日告警')}
            value={business.alerts_today}
            suffix={t('次')}
            color={business.alerts_today === 0 ? '#52c41a' : '#faad14'}
            icon={<Server size={20} />}
          />
        </Col>
        <Col xs={12} sm={8} lg={4}>
          <StatCard
            title={t('异常/冷却渠道')}
            value={business.abnormal_channels}
            sub={`${t('共')} ${business.total_channels} ${t('个')}`}
            color={business.abnormal_channels === 0 ? '#52c41a' : '#f5222d'}
            icon={<Server size={20} />}
          />
        </Col>
      </Row>

      {/* 请求量趋势 */}
      <Row gutter={[12, 12]}>
        <Col xs={24} lg={12}>
          <Card title={t('今日请求量趋势')}>
            <BarChart data={request_trend} getY={(d) => d.total} color='#1890ff' />
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card title={t('今日错误率趋势')}>
            <MiniLineChart
              data={request_trend}
              getY={(d) => d.error_rate}
              color='#f5222d'
              height={200}
              formatY={(v) => v.toFixed(1) + '%'}
            />
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card title={t('系统资源趋势（最近 24h）')}>
            <MultiLineChart
              data={system_trend}
              lines={[
                { label: 'CPU', color: '#1890ff', getY: (d) => d.cpu },
                { label: t('内存'), color: '#52c41a', getY: (d) => d.memory },
                { label: t('磁盘'), color: '#faad14', getY: (d) => d.disk },
              ]}
              height={220}
            />
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card title={t('Top 5 活跃模型')}>
            {data.top_models && data.top_models.length > 0 ? (
              <div style={{ padding: '12px 0' }}>
                {data.top_models.map((item, idx) => {
                  const maxCount = Math.max(...data.top_models.map((d) => d.count), 1);
                  return (
                    <div key={idx} style={{ display: 'flex', alignItems: 'center', marginBottom: 12, gap: 8 }}>
                      <Text style={{ width: 120, textAlign: 'right', flexShrink: 0 }} ellipsis={{ showTooltip: true }}>
                        {item.model_name || t('未知模型')}
                      </Text>
                      <div
                        style={{
                          flex: 1,
                          height: 12,
                          background: '#f5f5f5',
                          borderRadius: 6,
                          overflow: 'hidden',
                        }}
                      >
                        <div
                          style={{
                            width: `${(item.count / maxCount) * 100}%`,
                            height: '100%',
                            background: '#1890ff',
                            borderRadius: 6,
                          }}
                        />
                      </div>
                      <Text style={{ width: 60, flexShrink: 0 }} type='secondary'>
                        {item.count.toLocaleString()}
                      </Text>
                    </div>
                  );
                })}
              </div>
            ) : (
              <div style={{ height: 220, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Empty description={t('暂无数据')} />
              </div>
            )}
          </Card>
        </Col>
      </Row>

      {/* 告警统计 */}
      {alertStats && (
        <Row gutter={[12, 12]} style={{ marginTop: 16 }}>
          <Col xs={24} lg={12}>
            <Card title={t('近 7 天告警趋势')}>
              <BarChart
                data={alertStats.trend || []}
                getY={(d) => d.count}
                color='#faad14'
                formatLabel={(d) => d.date}
              />
            </Card>
          </Col>
          <Col xs={24} lg={12}>
            <Card title={t('告警类型分布')}>
              {alertStats.type_distribution && alertStats.type_distribution.length > 0 ? (
                <div style={{ padding: '12px 0' }}>
                  {alertStats.type_distribution.map((item, idx) => {
                    const maxCount = Math.max(...alertStats.type_distribution.map((d) => d.count), 1);
                    const typeLabels = {
                      test: t('测试告警'),
                      cpu_high: 'CPU',
                      memory_high: t('内存'),
                      disk_high: t('磁盘'),
                      channel_mass_fail: t('渠道故障'),
                      all_channel_down: t('全部不可用'),
                      error_rate: t('错误率'),
                      slow_request: t('慢请求'),
                      daily_report: t('日报'),
                      low_balance: t('余额不足'),
                      quota_exhausted: t('额度耗尽'),
                    };
                    return (
                      <div key={idx} style={{ display: 'flex', alignItems: 'center', marginBottom: 8, gap: 8 }}>
                        <Text style={{ width: 80, textAlign: 'right', flexShrink: 0 }}>
                          {typeLabels[item.type] || item.type}
                        </Text>
                        <div
                          style={{
                            flex: 1,
                            height: 20,
                            background: '#f0f0f0',
                            borderRadius: 4,
                            overflow: 'hidden',
                          }}
                        >
                          <div
                            style={{
                              width: `${(item.count / maxCount) * 100}%`,
                              height: '100%',
                              background: '#faad14',
                              borderRadius: 4,
                              minWidth: item.count > 0 ? 4 : 0,
                            }}
                          />
                        </div>
                        <Text style={{ width: 40, flexShrink: 0 }}>{item.count}</Text>
                      </div>
                    );
                  })}
                </div>
              ) : (
                <Empty description={t('暂无告警数据')} />
              )}
            </Card>
          </Col>
        </Row>
      )}
    </div>
  );
}
