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
  Form,
  Radio,
  RadioGroup,
  Row,
  Space,
  Spin,
  Switch,
  Tag,
  Typography,
} from '@douyinfe/semi-ui';
import { API, showError, showSuccess } from '../../../helpers';
import { useTranslation } from 'react-i18next';

export default function SettingsRegionBlock() {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [settings, setSettings] = useState({
    enabled: false,
    countries: 'CN',
    whitelist: '',
    scope: 'page',
    allow_admin_pass: true,
  });

  const loadSettings = async () => {
    setLoading(true);
    try {
      const res = await API.get('/api/region-block/');
      if (res.data.success) {
        setSettings({
          enabled: !!res.data.data.enabled,
          countries: res.data.data.countries || 'CN',
          whitelist: res.data.data.whitelist || '',
          scope: res.data.data.scope === 'all' ? 'all' : 'page',
          allow_admin_pass: res.data.data.allow_admin_pass !== false,
        });
      } else {
        showError(res.data.message || t('加载地区限制配置失败'));
      }
    } catch (error) {
      showError(t('加载地区限制配置失败'));
    } finally {
      setLoading(false);
    }
  };

  const saveSettings = async () => {
    setSaving(true);
    try {
      const res = await API.put('/api/region-block/', settings);
      if (res.data.success) {
        showSuccess(t('地区限制配置已保存'));
        loadSettings();
      } else {
        showError(res.data.message || t('保存失败'));
      }
    } catch (error) {
      showError(t('保存失败'));
    } finally {
      setSaving(false);
    }
  };

  useEffect(() => {
    loadSettings();
  }, []);

  return (
    <Spin spinning={loading}>
      {settings.enabled ? (
        <Banner
          type='warning'
          description={
            <Space>
              <Tag color='red' size='large'>
                {t('已启用')}
              </Tag>
              <Typography.Text>
                {t('已对指定地区启用访问限制')}
              </Typography.Text>
            </Space>
          }
          style={{ marginBottom: 16 }}
        />
      ) : (
        <Banner
          type='info'
          description={
            <Space>
              <Tag color='green' size='large'>
                {t('未启用')}
              </Tag>
              <Typography.Text>{t('未对任何地区限制访问')}</Typography.Text>
            </Space>
          }
          style={{ marginBottom: 16 }}
        />
      )}

      <Form style={{ marginBottom: 15 }}>
        <Form.Section text={t('地区访问限制（基于 Cloudflare）')}>
          <Typography.Text
            type='tertiary'
            style={{ marginBottom: 16, display: 'block' }}
          >
            {t(
              '基于 Cloudflare 的 CF-IPCountry 请求头判定来源国家，命中拦截国家时返回限制页面。仅对经过 Cloudflare 的流量生效；白名单 IP 即使来自被拦地区也放行。',
            )}
          </Typography.Text>

          <Row gutter={16}>
            <Col xs={24} sm={12} md={8}>
              <div style={{ marginBottom: 12 }}>
                <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                  {t('启用地区限制')}
                </Typography.Text>
                <Switch
                  checked={settings.enabled}
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(v) => setSettings((p) => ({ ...p, enabled: v }))}
                />
              </div>
            </Col>
            <Col xs={24} sm={12} md={8}>
              <div style={{ marginBottom: 12 }}>
                <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                  {t('放行管理员')}
                </Typography.Text>
                <Switch
                  checked={settings.allow_admin_pass}
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(v) =>
                    setSettings((p) => ({ ...p, allow_admin_pass: v }))
                  }
                />
                <Typography.Text
                  type='tertiary'
                  size='small'
                  style={{ display: 'block', marginTop: 4 }}
                >
                  {t('登录的管理员不受限制')}
                </Typography.Text>
              </div>
            </Col>
            <Col xs={24} sm={12} md={8}>
              <div style={{ marginBottom: 12 }}>
                <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                  {t('拦截范围')}
                </Typography.Text>
                <RadioGroup
                  type='button'
                  value={settings.scope}
                  onChange={(e) =>
                    setSettings((p) => ({ ...p, scope: e.target.value }))
                  }
                >
                  <Radio value='page'>{t('仅前端页面')}</Radio>
                  <Radio value='all'>{t('页面 + API')}</Radio>
                </RadioGroup>
                <Typography.Text
                  type='tertiary'
                  size='small'
                  style={{ display: 'block', marginTop: 4 }}
                >
                  {t('“仅前端页面”不影响 /v1 API 转发')}
                </Typography.Text>
              </div>
            </Col>
          </Row>

          <Row gutter={16} style={{ marginTop: 8 }}>
            <Col xs={24} sm={12}>
              <Form.Input
                label={t('拦截国家/地区码')}
                value={settings.countries}
                placeholder='CN'
                onChange={(v) => setSettings((p) => ({ ...p, countries: v }))}
              />
              <Typography.Text type='tertiary' size='small'>
                {t('大写 ISO 国家码，英文逗号分隔，如 CN,HK。默认 CN')}
              </Typography.Text>
            </Col>
            <Col xs={24} sm={12}>
              <Form.TextArea
                label={t('白名单 IP / 网段')}
                value={settings.whitelist}
                placeholder='1.2.3.4, 203.0.113.0/24'
                onChange={(v) => setSettings((p) => ({ ...p, whitelist: v }))}
                autosize={{ minRows: 2, maxRows: 5 }}
                style={{ fontFamily: 'JetBrains Mono, Consolas' }}
              />
              <Typography.Text type='tertiary' size='small'>
                {t('英文逗号分隔，支持单 IP 与 CIDR，命中即放行（国内也可访问）')}
              </Typography.Text>
            </Col>
          </Row>

          <Row style={{ marginTop: 20 }}>
            <Button type='primary' onClick={saveSettings} loading={saving}>
              {t('保存地区限制设置')}
            </Button>
          </Row>
        </Form.Section>
      </Form>
    </Spin>
  );
}
