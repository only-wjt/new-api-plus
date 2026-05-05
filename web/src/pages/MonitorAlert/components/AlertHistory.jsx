/*
Copyright (C) 2025 QuantumNous
*/

import React, { useEffect, useState } from 'react';
import {
  Table,
  Tag,
  Select,
  Button,
  Space,
  Modal,
  Typography,
  Empty,
  Tooltip,
} from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, showError } from '../../../helpers';

const { Text, Paragraph } = Typography;

const ALERT_TYPE_LABELS = {
  test: { label: '测试告警', color: 'blue' },
  cpu_high: { label: 'CPU 过高', color: 'orange' },
  memory_high: { label: '内存过高', color: 'orange' },
  disk_high: { label: '磁盘不足', color: 'red' },
  channel_mass_fail: { label: '渠道大面积故障', color: 'red' },
  all_channel_down: { label: '所有渠道不可用', color: 'red' },
  error_rate: { label: '错误率异常', color: 'red' },
  slow_request: { label: '慢请求告警', color: 'orange' },
  daily_report: { label: '每日日报', color: 'green' },
  low_balance: { label: '余额不足', color: 'orange' },
  quota_exhausted: { label: '额度耗尽', color: 'red' },
};

const STATUS_LABELS = {
  sent: { label: '已发送', color: 'green' },
  failed: { label: '失败', color: 'red' },
};

const renderMarkdown = (text) => {
  if (!text) return { __html: '' };
  let html = text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/\*\*(.*?)\*\*/g, '<strong>$1</strong>')
    .replace(/## (.*?)\n/g, '<strong style="font-size: 1.1em; color: #333; display: block; margin-top: 8px;">$1</strong>\n');
  return { __html: html };
};

export default function AlertHistory() {
  const { t } = useTranslation();
  const [data, setData] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [filterType, setFilterType] = useState('');
  const [detailModal, setDetailModal] = useState({ visible: false, item: null });

  const fetchData = async () => {
    setLoading(true);
    try {
      const params = new URLSearchParams();
      params.set('p', page - 1);
      params.set('page_size', pageSize);
      if (filterType) params.set('type', filterType);
      const res = await API.get(`/api/monitor_alert/alert_history?${params}`);
      if (res.data.success) {
        setData(res.data.data || []);
        setTotal(res.data.total || 0);
      } else {
        showError(res.data.message || t('加载失败'));
      }
    } catch (e) {
      showError(t('加载失败'));
    }
    setLoading(false);
  };

  useEffect(() => {
    fetchData();
  }, [page, pageSize, filterType]);

  const formatTime = (t) => {
    if (!t) return '-';
    const d = new Date(t);
    return d.toLocaleString('zh-CN', { hour12: false });
  };

  const columns = [
    {
      title: t('时间'),
      dataIndex: 'created_at',
      width: 180,
      render: (v) => formatTime(v),
    },
    {
      title: t('类型'),
      dataIndex: 'type',
      width: 160,
      render: (v) => {
        const meta = ALERT_TYPE_LABELS[v] || { label: v, color: 'grey' };
        return <Tag color={meta.color}>{t(meta.label)}</Tag>;
      },
    },
    {
      title: t('标题'),
      dataIndex: 'title',
      ellipsis: { showTitle: true },
    },
    {
      title: t('状态'),
      dataIndex: 'status',
      width: 100,
      render: (v, record) => {
        const meta = STATUS_LABELS[v] || { label: v, color: 'grey' };
        const tag = <Tag color={meta.color}>{t(meta.label)}</Tag>;
        if (v === 'failed' && record.error_msg) {
          return <Tooltip content={record.error_msg}>{tag}</Tooltip>;
        }
        return tag;
      },
    },
    {
      title: t('操作'),
      width: 100,
      render: (_, item) => (
        <Button
          theme='borderless'
          type='primary'
          size='small'
          onClick={() => setDetailModal({ visible: true, item })}
        >
          {t('查看')}
        </Button>
      ),
    },
  ];

  return (
    <div style={{ padding: '12px 0' }}>
      <Space style={{ marginBottom: 16 }}>
        <Text>{t('告警类型')}：</Text>
        <Select
          value={filterType}
          onChange={(v) => {
            setFilterType(v);
            setPage(1);
          }}
          style={{ width: 200 }}
        >
          <Select.Option value=''>{t('全部')}</Select.Option>
          {Object.entries(ALERT_TYPE_LABELS).map(([k, v]) => (
            <Select.Option key={k} value={k}>
              {t(v.label)}
            </Select.Option>
          ))}
        </Select>
        <Button onClick={fetchData} loading={loading}>
          {t('刷新')}
        </Button>
      </Space>

      <Table
        columns={columns}
        dataSource={data}
        rowKey='id'
        loading={loading}
        empty={<Empty description={t('暂无告警记录')} />}
        pagination={{
          currentPage: page,
          pageSize,
          total,
          showSizeChanger: true,
          pageSizeOpts: [10, 20, 50, 100],
          onPageChange: (p) => setPage(p),
          onPageSizeChange: (s) => {
            setPageSize(s);
            setPage(1);
          },
        }}
      />

      <Modal
        title={detailModal.item?.title || t('告警详情')}
        visible={detailModal.visible}
        onCancel={() => setDetailModal({ visible: false, item: null })}
        footer={null}
        width={700}
      >
        {detailModal.item && (
          <div>
            <Paragraph>
              <Space>
                <Text strong>{t('时间')}:</Text>
                <Text>{formatTime(detailModal.item.created_at)}</Text>
              </Space>
            </Paragraph>
            <Paragraph>
              <Space>
                <Text strong>{t('状态')}:</Text>
                <Tag color={STATUS_LABELS[detailModal.item.status]?.color || 'grey'}>
                  {t(STATUS_LABELS[detailModal.item.status]?.label || detailModal.item.status)}
                </Tag>
              </Space>
            </Paragraph>
            <Paragraph>
              <Text strong>{t('内容')}:</Text>
            </Paragraph>
            <pre
              style={{
                background: '#f5f5f5',
                padding: 12,
                borderRadius: 4,
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-all',
                maxHeight: 400,
                overflow: 'auto',
              }}
              dangerouslySetInnerHTML={renderMarkdown(detailModal.item.content)}
            />
            {detailModal.item.status === 'failed' && detailModal.item.error_msg && (
              <div style={{ marginTop: 12 }}>
                <Text strong type='danger'>{t('失败原因')}:</Text>
                <pre
                  style={{
                    background: '#fff1f0',
                    padding: 8,
                    borderRadius: 4,
                    color: '#cf1322',
                    whiteSpace: 'pre-wrap',
                    wordBreak: 'break-all',
                    marginTop: 4,
                  }}
                >
                  {detailModal.item.error_msg}
                </pre>
              </div>
            )}
          </div>
        )}
      </Modal>
    </div>
  );
}
