import React, { useEffect, useState } from 'react';
import { Table, Tag, Button, Space, Typography, Empty, Select, Tabs, TabPane, Progress } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, showError } from '../../../helpers';

const { Text } = Typography;

function healthColor(score) {
  if (score >= 90) return '#52c41a';
  if (score >= 70) return '#faad14';
  return '#f5222d';
}

export default function GroupStability() {
  const { t } = useTranslation();
  const [data, setData] = useState([]);
  const [loading, setLoading] = useState(false);
  const [period, setPeriod] = useState('today');
  const [dimension, setDimension] = useState('group');

  const fetchData = async () => {
    setLoading(true);
    try {
      const res = await API.get(`/api/monitor_alert/group_stability?dimension=${dimension}&period=${period}`);
      if (res.data.success) setData(res.data.data || []);
      else showError(res.data.message);
    } catch (e) { showError(t('加载失败')); }
    setLoading(false);
  };

  useEffect(() => { fetchData(); }, [period, dimension]);

  const now = new Date();
  const todayStart = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const timeLabel = period === 'today' ? `${todayStart.toLocaleDateString('zh-CN')} 00:00 - ${now.toLocaleTimeString('zh-CN', { hour12: false })}` : period === '1h' ? t('最近 1 小时') : period === '7d' ? t('最近 7 天') : '';

  const columns = [
    { title: dimension === 'group' ? t('分组') : dimension === 'model' ? t('模型') : t('渠道类型'), dataIndex: 'group_name', width: 200 },
    ...(dimension !== 'model' ? [{ title: t('渠道数'), dataIndex: 'channel_count', width: 100 }] : []),
    { title: t('请求数'), dataIndex: 'total_requests', width: 120, sorter: (a, b) => a.total_requests - b.total_requests },
    { title: t('成功'), dataIndex: 'success_count', width: 100 },
    { title: t('失败'), dataIndex: 'error_count', width: 100, sorter: (a, b) => a.error_count - b.error_count },
    { title: t('成功率'), dataIndex: 'success_rate', width: 120, sorter: (a, b) => a.success_rate - b.success_rate, render: (v) => <Text style={{ color: v >= 95 ? '#52c41a' : v >= 80 ? '#faad14' : '#f5222d' }}>{v.toFixed(1)}%</Text> },
    { title: t('平均响应'), dataIndex: 'avg_response_time', width: 120, render: (v) => v > 0 ? `${v.toFixed(1)}s` : '-' },
    { title: t('健康度'), dataIndex: 'health_score', width: 140, sorter: (a, b) => a.health_score - b.health_score, render: (v) => <Space><Progress percent={v} size='small' stroke={healthColor(v)} style={{ width: 60 }} showInfo={false} /><Text style={{ color: healthColor(v) }}>{v}</Text></Space> },
  ];

  return (
    <div style={{ padding: '12px 0' }}>
      <Space style={{ marginBottom: 16 }}>
        <Tabs type='button' activeKey={dimension} onChange={setDimension} style={{ marginBottom: 0 }}>
          <TabPane tab={t('按业务分组')} itemKey='group' />
          <TabPane tab={t('按模型')} itemKey='model' />
          <TabPane tab={t('按渠道类型')} itemKey='channel_type' />
        </Tabs>
      </Space>
      <Space style={{ marginBottom: 16 }}>
        <Select value={period} onChange={setPeriod} style={{ width: 160 }}>
          <Select.Option value='1h'>{t('最近 1 小时')}</Select.Option>
          <Select.Option value='today'>{t('今日')}</Select.Option>
          <Select.Option value='7d'>{t('最近 7 天')}</Select.Option>
        </Select>
        <Text type='tertiary' size='small'>{timeLabel}</Text>
        <Button onClick={fetchData} loading={loading}>{t('刷新')}</Button>
      </Space>

      <Table columns={columns} dataSource={data} rowKey='group_name' loading={loading} empty={<Empty description={t('暂无数据')} />} pagination={false} />
    </div>
  );
}
