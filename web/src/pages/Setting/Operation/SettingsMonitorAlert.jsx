/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/

import React, { useState, useRef, useEffect } from 'react';
import { Button, Card, Col, Divider, Form, Row, Space, Typography, Select } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import { API, showError, showSuccess, showWarning } from '../../../helpers';

const { Text } = Typography;

const PRESET_CONFIGS = {
  light: {
    name: '轻度监控',
    check_interval_minutes: 10,
    alert_cooldown_minutes: 60,
    cpu_alert_threshold: 95,
    memory_alert_threshold: 90,
    disk_alert_threshold: 95,
    error_rate_threshold: 50,
    slow_request_threshold_sec: 120,
  },
  medium: {
    name: '中度监控（推荐）',
    check_interval_minutes: 5,
    alert_cooldown_minutes: 30,
    cpu_alert_threshold: 90,
    memory_alert_threshold: 85,
    disk_alert_threshold: 90,
    error_rate_threshold: 30,
    slow_request_threshold_sec: 60,
  },
  heavy: {
    name: '重度监控',
    check_interval_minutes: 3,
    alert_cooldown_minutes: 15,
    cpu_alert_threshold: 85,
    memory_alert_threshold: 80,
    disk_alert_threshold: 85,
    error_rate_threshold: 20,
    slow_request_threshold_sec: 30,
  },
};

export default function SettingsMonitorAlert({ options, refresh }) {
  const { t } = useTranslation();
  const [testLoading, setTestLoading] = useState(false);
  const [saveLoading, setSaveLoading] = useState(false);
  const formRef = useRef();
  const [config, setConfig] = useState({
    enabled: false,
    serverchan_send_key: '',
    site_name: '',
    check_interval_minutes: 5,
    alert_cooldown_minutes: 30,
    timezone: 'Asia/Shanghai',
    cpu_alert_enabled: true,
    cpu_alert_threshold: 90,
    memory_alert_enabled: true,
    memory_alert_threshold: 85,
    disk_alert_enabled: true,
    disk_alert_threshold: 90,
    channel_mass_fail_enabled: true,
    channel_mass_fail_count: 3,
    all_channel_down_enabled: true,
    error_rate_alert_enabled: true,
    error_rate_threshold: 30,
    error_rate_min_samples: 10,
    slow_request_alert_enabled: true,
    slow_request_threshold_sec: 60,
    slow_stream_ttfb_threshold_sec: 10,
    slow_request_min_count: 5,
    daily_report_enabled: false,
    daily_report_hour: 8,
    balance_alert_enabled: true,
    low_balance_threshold: 5.0,
    quota_exhausted_alert_enabled: true,
  });
  const [configRow, setConfigRow] = useState(null);

  useEffect(() => {
    const newConfig = { ...config };
    Object.keys(newConfig).forEach((key) => {
      const optKey = `monitor_alert_setting.${key}`;
      if (options[optKey] !== undefined) {
        const val = options[optKey];
        if (typeof newConfig[key] === 'boolean') {
          newConfig[key] = val === true || val === 'true';
        } else if (typeof newConfig[key] === 'number') {
          newConfig[key] = Number(val) || newConfig[key];
        } else {
          newConfig[key] = val;
        }
      }
    });
    setConfig(newConfig);
    setConfigRow(JSON.parse(JSON.stringify(newConfig)));
    if (formRef.current) {
      formRef.current.setValues(newConfig);
    }
  }, [options]);

  const handleTestAlert = async () => {
    setTestLoading(true);
    try {
      const res = await API.post('/api/monitor_alert/test');
      if (res.data.success) {
        showSuccess(t('测试告警已发送，请检查微信'));
      } else {
        showError(res.data.message);
      }
    } catch (error) {
      showError(t('测试失败'));
    }
    setTestLoading(false);
  };

  const handleSave = async () => {
    if (configRow && JSON.stringify(config) === JSON.stringify(configRow)) {
      return showWarning(t('你似乎并没有修改什么'));
    }

    setSaveLoading(true);
    try {
      const changedKeys = Object.keys(config).filter((key) => {
        return !configRow || config[key] !== configRow[key];
      });

      const requests = changedKeys.map((key) => {
        let value = config[key];
        if (typeof value === 'boolean') {
          value = String(value);
        } else {
          value = String(value);
        }
        return API.put('/api/option/', {
          key: `monitor_alert_setting.${key}`,
          value,
        });
      });

      const results = await Promise.all(requests);
      const allSuccess = results.every((res) => res?.data?.success);
      if (allSuccess) {
        showSuccess(t('保存成功'));
        setConfigRow(JSON.parse(JSON.stringify(config)));
        if (refresh) refresh();
      } else {
        showError(t('部分保存失败，请重试'));
      }
    } catch (error) {
      showError(t('保存失败，请重试'));
    } finally {
      setSaveLoading(false);
    }
  };

  const applyPreset = (preset) => {
    const presetConfig = PRESET_CONFIGS[preset];
    const newConfig = { ...config, ...presetConfig };
    delete newConfig.name;
    setConfig(newConfig);
    if (formRef.current) {
      formRef.current.setValues(newConfig);
    }
    showSuccess(t(`已应用${presetConfig.name}配置`));
  };

  return (
    <Card
      title={<Space><Text>{t('监控告警设置')}</Text></Space>}
      headerExtraContent={
        <Space>
          <Select
            placeholder={t('应用推荐配置')}
            style={{ width: 180 }}
            onChange={applyPreset}
          >
            <Select.Option value="light">{t('轻度监控')}</Select.Option>
            <Select.Option value="medium">{t('中度监控（推荐）')}</Select.Option>
            <Select.Option value="heavy">{t('重度监控')}</Select.Option>
          </Select>
          <Button theme='light' type='primary' onClick={handleTestAlert} loading={testLoading}>
            {t('发送测试告警')}
          </Button>
          <Button type='primary' onClick={handleSave} loading={saveLoading}>
            {t('保存设置')}
          </Button>
        </Space>
      }
    >
      <Form 
        labelPosition='left' 
        labelAlign='left'
        getFormApi={(api) => (formRef.current = api)}
        onValueChange={(values) => setConfig({ ...config, ...values })}
      >
        <Form.Switch
          field='enabled'
          label={t('启用监控告警')}
        />
        <Form.Input
          field='serverchan_send_key'
          label={t('Server酱 SendKey')}
          placeholder={t('请输入 Server酱 SendKey')}
          mode='password'
        />
        <Form.Input
          field='site_name'
          label={t('站点名称')}
          placeholder={t('用于区分多站点')}
        />
        <Row gutter={16}>
          <Col span={8}>
            <Form.InputNumber
              field='check_interval_minutes'
              label={t('检查间隔（分钟）')}
              min={1}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='alert_cooldown_minutes'
              label={t('告警冷却（分钟）')}
              min={1}
            />
          </Col>
          <Col span={8}>
            <Form.Input
              field='timezone'
              label={t('时区')}
              placeholder='Asia/Shanghai'
            />
          </Col>
        </Row>

        <Divider margin='12px'>{t('系统资源告警')}</Divider>
        <Row gutter={16}>
          <Col span={8}>
            <Form.Switch
              field='cpu_alert_enabled'
              label={t('CPU 告警')}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='cpu_alert_threshold'
              label={t('CPU 阈值 (%)')}
              min={1}
              max={100}
            />
          </Col>
        </Row>
        <Row gutter={16}>
          <Col span={8}>
            <Form.Switch
              field='memory_alert_enabled'
              label={t('内存告警')}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='memory_alert_threshold'
              label={t('内存阈值 (%)')}
              min={1}
              max={100}
            />
          </Col>
        </Row>
        <Row gutter={16}>
          <Col span={8}>
            <Form.Switch
              field='disk_alert_enabled'
              label={t('磁盘告警')}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='disk_alert_threshold'
              label={t('磁盘阈值 (%)')}
              min={1}
              max={100}
            />
          </Col>
        </Row>

        <Divider margin='12px'>{t('渠道告警')}</Divider>
        <Row gutter={16}>
          <Col span={8}>
            <Form.Switch
              field='balance_alert_enabled'
              label={t('余额告警')}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='low_balance_threshold'
              label={t('低余额阈值 ($)')}
              min={0}
              step={0.5}
            />
          </Col>
        </Row>
        <Form.Switch
          field='quota_exhausted_alert_enabled'
          label={t('额度耗尽监控（日志兜底）')}
        />
        <Row gutter={16}>
          <Col span={8}>
            <Form.Switch
              field='channel_mass_fail_enabled'
              label={t('大面积故障告警')}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='channel_mass_fail_count'
              label={t('触发阈值（渠道数）')}
              min={1}
            />
          </Col>
        </Row>
        <Form.Switch
          field='all_channel_down_enabled'
          label={t('全部渠道不可用告警')}
        />

        <Divider margin='12px'>{t('错误率告警')}</Divider>
        <Form.Switch
          field='error_rate_alert_enabled'
          label={t('启用错误率告警')}
        />
        <Row gutter={16}>
          <Col span={8}>
            <Form.InputNumber
              field='error_rate_threshold'
              label={t('错误率阈值 (%)')}
              min={1}
              max={100}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='error_rate_min_samples'
              label={t('最小样本数')}
              min={1}
            />
          </Col>
        </Row>

        <Divider margin='12px'>{t('慢请求告警')}</Divider>
        <Form.Switch
          field='slow_request_alert_enabled'
          label={t('启用慢请求告警')}
        />
        <Row gutter={16}>
          <Col span={8}>
            <Form.InputNumber
              field='slow_request_threshold_sec'
              label={t('非流式总耗时阈值（秒）')}
              min={1}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='slow_stream_ttfb_threshold_sec'
              label={t('流式首字延迟阈值（秒）')}
              min={1}
            />
          </Col>
          <Col span={8}>
            <Form.InputNumber
              field='slow_request_min_count'
              label={t('触发告警数量')}
              min={1}
            />
          </Col>
        </Row>

        <Divider margin='12px'>{t('每日日报')}</Divider>
        <Form.Switch
          field='daily_report_enabled'
          label={t('启用每日日报')}
        />
        <Form.InputNumber
          field='daily_report_hour'
          label={t('发送时间（小时）')}
          min={0}
          max={23}
        />
      </Form>
    </Card>
  );
}
