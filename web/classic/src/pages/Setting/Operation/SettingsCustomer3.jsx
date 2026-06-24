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

import React, { useEffect, useState } from 'react';
import {
  Banner,
  Button,
  Col,
  Descriptions,
  Form,
  InputNumber,
  Row,
  Space,
  Spin,
  Switch,
  Typography,
} from '@douyinfe/semi-ui';
import { API, showError, showSuccess } from '../../../helpers';
import { useTranslation } from 'react-i18next';

export default function SettingsCustomer3() {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [settings, setSettings] = useState({
    enabled: false,
    interval_hours: 6,
    min_step: 5,
  });
  const [stats, setStats] = useState(null);

  const load = async () => {
    setLoading(true);
    try {
      const res = await API.get('/api/trajectory/customer3');
      if (res.data.success) {
        const s = res.data.data.setting || {};
        setSettings({
          enabled: !!s.enabled,
          interval_hours: Number(s.interval_hours) || 6,
          min_step: Number(s.min_step) || 5,
        });
        setStats(res.data.data.stats || null);
      } else {
        showError(res.data.message || t('加载客户3配置失败'));
      }
    } catch (e) {
      showError(t('加载客户3配置失败'));
    } finally {
      setLoading(false);
    }
  };

  const save = async () => {
    setSaving(true);
    try {
      const res = await API.put('/api/trajectory/customer3', settings);
      if (res.data.success) {
        showSuccess(t('客户3配置已保存'));
        load();
      } else {
        showError(res.data.message || t('保存失败'));
      }
    } catch (e) {
      showError(t('保存失败'));
    } finally {
      setSaving(false);
    }
  };

  const trigger = async () => {
    setExporting(true);
    try {
      const res = await API.post('/api/trajectory/customer3/export');
      if (res.data.success) {
        showSuccess(res.data.message || t('已在后台触发导出'));
        setTimeout(load, 3000);
      } else {
        showError(res.data.message || t('触发失败'));
      }
    } catch (e) {
      showError(t('触发失败'));
    } finally {
      setExporting(false);
    }
  };

  useEffect(() => {
    load();
  }, []);

  return (
    <Spin spinning={loading}>
      <Form style={{ marginBottom: 15 }}>
        <Form.Section text={t('客户3 数据导出')}>
          <Banner
            type='info'
            closeIcon={null}
            style={{ marginBottom: 12 }}
            description={t(
              '按客户3标准（CLI/claude-code、session 聚合、step≥设定值、无报错、末轮不中断、含 think 或 content、opus-4-8 以上）从采集数据中筛选并按模型复制到 by-model/{model}/sessions/。增量导出，已导出的 session 自动跳过。完全旁路，异步执行，不影响线上接口。',
            )}
          />
          <Row gutter={16}>
            <Col xs={24} sm={8}>
              <div style={{ marginBottom: 12 }}>
                <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                  {t('启用定时导出')}
                </Typography.Text>
                <Switch
                  checked={settings.enabled}
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(v) => setSettings((p) => ({ ...p, enabled: v }))}
                />
              </div>
            </Col>
            <Col xs={24} sm={8}>
              <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                {t('定时间隔（小时）')}
              </Typography.Text>
              <InputNumber
                min={1}
                max={168}
                value={settings.interval_hours}
                onChange={(v) =>
                  setSettings((p) => ({ ...p, interval_hours: Number(v) || 6 }))
                }
                style={{ width: '100%' }}
              />
            </Col>
            <Col xs={24} sm={8}>
              <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                {t('最小轮数 step')}
              </Typography.Text>
              <InputNumber
                min={1}
                max={200}
                value={settings.min_step}
                onChange={(v) =>
                  setSettings((p) => ({ ...p, min_step: Number(v) || 5 }))
                }
                style={{ width: '100%' }}
              />
            </Col>
          </Row>

          <Row style={{ marginTop: 8 }}>
            <Space>
              <Button type='primary' onClick={save} loading={saving}>
                {t('保存客户3配置')}
              </Button>
              <Button onClick={trigger} loading={exporting}>
                {t('立即导出一次')}
              </Button>
            </Space>
          </Row>

          {stats ? (
            <Descriptions
              align='center'
              size='small'
              style={{ marginTop: 16 }}
              data={[
                { key: t('输出目录'), value: stats.output_dir || '-' },
                { key: t('累计 step≥5'), value: String(stats.step5_total ?? 0) },
                { key: t('累计 step≥20'), value: String(stats.step20_total ?? 0) },
              ]}
            />
          ) : null}
        </Form.Section>
      </Form>
    </Spin>
  );
}
