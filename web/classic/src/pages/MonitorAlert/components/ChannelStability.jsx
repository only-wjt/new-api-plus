import React, { useEffect, useState } from 'react';
import { Table, Tag, Button, Space, Modal, Typography, Empty, Select, Progress, Tooltip } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, showError } from '../../../helpers';

const { Text } = Typography;

function healthColor(score) {
  if (score >= 90) return 'green';
  if (score >= 70) return 'orange';
  return 'red';
}

function stars(score) {
  const n = Math.ceil(score / 20);
  return '⭐'.repeat(Math.max(n, 1));
}

const STATUS_MAP = { 1: { label: '启用', color: 'green' }, 2: { label: '手动禁用', color: 'grey' }, 3: { label: '自动禁用', color: 'red' } };

export default function ChannelStability() {
  const { t } = useTranslation();
  const [data, setData] = useState([]);
  const [loading, setLoading] = useState(false);
  const [period, setPeriod] = useState('today');
  const [detail, setDetail] = useState(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const fetchData = async () => {
    setLoading(true);
    try {
      const res = await API.get(`/api/monitor_alert/channel_stability?period=${period}`);
      if (res.data.success) setData(res.data.data || []);
      else showError(res.data.message);
    } catch (e) { showError(t('加载失败')); }
    setLoading(false);
  };

  const fetchDetail = async (id) => {
    setDetailLoading(true);
    try {
      const res = await API.get(`/api/monitor_alert/channel/${id}?period=${period}`);
      if (res.data.success) setDetail(res.data.data);
      else showError(res.data.message);
    } catch (e) { showError(t('加载失败')); }
    setDetailLoading(false);
  };

  useEffect(() => { fetchData(); }, [period]);

  const now = new Date();
  const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const timeLabel = period === 'today' ? `${todayStart.toLocaleDateString('zh-CN')} 00:00 - ${now.toLocaleTimeString('zh-CN', { hour12: false })}` : period === '1h' ? t('最近 1 小时') : period === '7d' ? t('最近 7 天') : '';

  const columns = [
    { title: t('渠道'), dataIndex: 'name', width: 160, render: (v, r) => <Button theme='borderless' type='primary' size='small' onClick={() => fetchDetail(r.id)}>{v}</Button> },
    { title: t('状态'), dataIndex: 'status', width: 100, render: (v) => { const s = STATUS_MAP[v] || { label: v, color: 'grey' }; return <Tag color={s.color}>{t(s.label)}</Tag>; } },
    { title: t('分组'), dataIndex: 'group', width: 100 },
    { title: t('请求数'), dataIndex: 'total_requests', width: 100, sorter: (a, b) => a.total_requests - b.total_requests },
    { title: t('成功率'), dataIndex: 'success_rate', width: 120, sorter: (a, b) => a.success_rate - b.success_rate, render: (v) => <Text style={{ color: v >= 95 ? '#52c41a' : v >= 80 ? '#faad14' : '#f5222d' }}>{v.toFixed(1)}%</Text> },
    { title: t('平均响应'), dataIndex: 'avg_response_time', width: 120, sorter: (a, b) => a.avg_response_time - b.avg_response_time, render: (v) => v > 0 ? `${v.toFixed(1)}s` : '-' },
    { title: 'P99', dataIndex: 'p99_response_time', width: 100, render: (v) => v > 0 ? `${v.toFixed(1)}s` : '-' },
    { title: t('错误数'), dataIndex: 'error_count', width: 100, sorter: (a, b) => a.error_count - b.error_count },
    { title: t('健康度'), dataIndex: 'health_score', width: 140, sorter: (a, b) => a.health_score - b.health_score, render: (v) => <Space><Progress percent={v} size='small' stroke={healthColor(v) === 'green' ? '#52c41a' : healthColor(v) === 'orange' ? '#faad14' : '#f5222d'} style={{ width: 60 }} showInfo={false} /><Text style={{ color: healthColor(v) === 'green' ? '#52c41a' : healthColor(v) === 'orange' ? '#faad14' : '#f5222d' }}>{v} {stars(v)}</Text></Space> },
  ];

  return (
    <div style={{ padding: '12px 0' }}>
      <Space style={{ marginBottom: 16 }}>
        <Select value={period} onChange={setPeriod} style={{ width: 160 }}>
          <Select.Option value='1h'>{t('最近 1 小时')}</Select.Option>
          <Select.Option value='today'>{t('今日')}</Select.Option>
          <Select.Option value='7d'>{t('最近 7 天')}</Select.Option>
        </Select>
        <Text type='tertiary' size='small'>{timeLabel}</Text>
        <Button onClick={fetchData} loading={loading}>{t('刷新')}</Button>
      </Space>

      <Table columns={columns} dataSource={data} rowKey='id' loading={loading} empty={<Empty description={t('暂无数据')} />} pagination={false} />

      <Modal title={detail?.channel?.name || t('渠道详情')} visible={!!detail} onCancel={() => setDetail(null)} footer={null} width={800}>
        {detail && (
          <div>
            <Space style={{ marginBottom: 12 }}>
              <Tag color={healthColor(detail.channel.health_score)}>{t('健康度')}: {detail.channel.health_score}</Tag>
              <Tag>{t('请求数')}: {detail.channel.total_requests}</Tag>
              <Tag>{t('成功率')}: {detail.channel.success_rate.toFixed(1)}%</Tag>
              <Tag>{t('错误数')}: {detail.channel.error_count}</Tag>
            </Space>
            {detail.error_distribution && detail.error_distribution.length > 0 && (
              <div style={{ marginBottom: 12 }}>
                <Text strong>{t('错误类型分布')}：</Text>
                <div style={{ marginTop: 8 }}>
                  {detail.error_distribution.map((e, i) => {
                    const typeText = e.type || '';
                    const shortType = typeText.length > 40 ? typeText.substring(0, 40) + '...' : typeText;
                    return (
                      <Tooltip key={i} content={typeText}>
                        <Tag color='red' style={{ marginBottom: 4, marginRight: 4, cursor: 'pointer' }}>
                          {shortType}: {e.count}
                        </Tag>
                      </Tooltip>
                    );
                  })}
                </div>
              </div>
            )}
            {detail.recent_errors && detail.recent_errors.length > 0 && (
              <div>
                <Text strong>{t('最近错误日志')}：</Text>
                <Table
                  dataSource={detail.recent_errors}
                  rowKey='id'
                  size='small'
                  pagination={false}
                  style={{ marginTop: 8 }}
                  columns={[
                    { title: t('时间'), dataIndex: 'created_at', width: 160, render: (v) => new Date(v * 1000).toLocaleString('zh-CN', { hour12: false }) },
                    { title: t('模型'), dataIndex: 'model_name', width: 160 },
                    { title: t('内容'), dataIndex: 'content', ellipsis: { showTitle: true } },
                  ]}
                />
              </div>
            )}
          </div>
        )}
      </Modal>
    </div>
  );
}
