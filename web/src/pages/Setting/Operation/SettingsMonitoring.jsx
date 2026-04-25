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

import React, { useEffect, useState, useRef } from 'react';
import { Button, Col, Form, Row, Spin, Switch, InputNumber, Typography } from '@douyinfe/semi-ui';
import {
  compareObjects,
  API,
  showError,
  showSuccess,
  showWarning,
  parseHttpStatusCodeRules,
} from '../../../helpers';
import { useTranslation } from 'react-i18next';
import HttpStatusCodeRulesInput from '../../../components/settings/HttpStatusCodeRulesInput';

export default function SettingsMonitoring(props) {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [inputs, setInputs] = useState({
    ChannelDisableThreshold: '',
    QuotaRemindThreshold: '',
    AutomaticDisableChannelEnabled: false,
    AutomaticEnableChannelEnabled: false,
    AutomaticDisableKeywords: '',
    AutomaticDisableStatusCodes: '401',
    AutomaticRetryStatusCodes:
      '100-199,300-399,401-407,409-499,500-503,505-523,525-599',
    'monitor_setting.auto_test_channel_enabled': false,
    'monitor_setting.auto_test_channel_minutes': 10,
  });
  const refForm = useRef();
  const [inputsRow, setInputsRow] = useState(inputs);

  // 健康度评分配置（独立管理，因为是 JSON 对象）
  const [healthConfig, setHealthConfig] = useState({
    enabled: false,
    window_minutes: 30,
    min_confidence_sample: 20,
  });
  const [healthConfigRow, setHealthConfigRow] = useState(null);

  // 冷却系统配置
  const defaultCooldownConfig = {
    enabled: true,
    fail_threshold: 3,
    slow_request_threshold_sec: 0,
    auth_cooldown_sec: 120,
    server_cooldown_sec: 60,
    timeout_cooldown_sec: 30,
    rate_limit_cooldown_sec: 60,
    soft_error_cooldown_sec: 60,
    slow_cooldown_sec: 30,
    max_cooldown_sec: 1800,
    min_cooldown_sec: 10,
    auto_ban_after_cooldowns: 0,
  };
  const [cooldownConfig, setCooldownConfig] = useState(defaultCooldownConfig);
  const [cooldownConfigRow, setCooldownConfigRow] = useState(null);
  const parsedAutoDisableStatusCodes = parseHttpStatusCodeRules(
    inputs.AutomaticDisableStatusCodes || '',
  );
  const parsedAutoRetryStatusCodes = parseHttpStatusCodeRules(
    inputs.AutomaticRetryStatusCodes || '',
  );

  function onSubmit() {
    const updateArray = compareObjects(inputs, inputsRow);
    if (!updateArray.length) return showWarning(t('你似乎并没有修改什么'));
    if (!parsedAutoDisableStatusCodes.ok) {
      const details =
        parsedAutoDisableStatusCodes.invalidTokens &&
        parsedAutoDisableStatusCodes.invalidTokens.length > 0
          ? `: ${parsedAutoDisableStatusCodes.invalidTokens.join(', ')}`
          : '';
      return showError(`${t('自动禁用状态码格式不正确')}${details}`);
    }
    if (!parsedAutoRetryStatusCodes.ok) {
      const details =
        parsedAutoRetryStatusCodes.invalidTokens &&
        parsedAutoRetryStatusCodes.invalidTokens.length > 0
          ? `: ${parsedAutoRetryStatusCodes.invalidTokens.join(', ')}`
          : '';
      return showError(`${t('自动重试状态码格式不正确')}${details}`);
    }
    const requestQueue = updateArray.map((item) => {
      let value = '';
      if (typeof inputs[item.key] === 'boolean') {
        value = String(inputs[item.key]);
      } else {
        const normalizedMap = {
          AutomaticDisableStatusCodes: parsedAutoDisableStatusCodes.normalized,
          AutomaticRetryStatusCodes: parsedAutoRetryStatusCodes.normalized,
        };
        value = normalizedMap[item.key] ?? inputs[item.key];
      }
      return API.put('/api/option/', {
        key: item.key,
        value,
      });
    });
    setLoading(true);
    Promise.all(requestQueue)
      .then((res) => {
        if (requestQueue.length === 1) {
          if (res.includes(undefined)) return;
        } else if (requestQueue.length > 1) {
          if (res.includes(undefined))
            return showError(t('部分保存失败，请重试'));
        }
        showSuccess(t('保存成功'));
        props.refresh();
      })
      .catch(() => {
        showError(t('保存失败，请重试'));
      })
      .finally(() => {
        setLoading(false);
      });
  }

  // 保存健康度配置
  function onSubmitHealthConfig() {
    if (
      healthConfigRow &&
      JSON.stringify(healthConfig) === JSON.stringify(healthConfigRow)
    ) {
      return showWarning(t('你似乎并没有修改什么'));
    }
    setLoading(true);
    API.put('/api/option/', {
      key: 'HealthConfig',
      value: JSON.stringify(healthConfig),
    })
      .then((res) => {
        if (res?.data?.success) {
          showSuccess(t('保存成功'));
          setHealthConfigRow({ ...healthConfig });
          if (props.refresh) props.refresh();
        } else {
          showError(res?.data?.message || t('保存失败'));
        }
      })
      .catch(() => showError(t('保存失败，请重试')))
      .finally(() => setLoading(false));
  }

  // 保存冷却配置
  function onSubmitCooldownConfig() {
    if (
      cooldownConfigRow &&
      JSON.stringify(cooldownConfig) === JSON.stringify(cooldownConfigRow)
    ) {
      return showWarning(t('你似乎并没有修改什么'));
    }
    setLoading(true);
    API.put('/api/option/', {
      key: 'CooldownConfig',
      value: JSON.stringify(cooldownConfig),
    })
      .then((res) => {
        if (res?.data?.success) {
          showSuccess(t('保存成功'));
          setCooldownConfigRow({ ...cooldownConfig });
          if (props.refresh) props.refresh();
        } else {
          showError(res?.data?.message || t('保存失败'));
        }
      })
      .catch(() => showError(t('保存失败，请重试')))
      .finally(() => setLoading(false));
  }

  useEffect(() => {
    const currentInputs = {};
    for (let key in props.options) {
      if (Object.keys(inputs).includes(key)) {
        currentInputs[key] = props.options[key];
      }
    }
    setInputs(currentInputs);
    setInputsRow(structuredClone(currentInputs));
    refForm.current.setValues(currentInputs);

    // 解析 HealthConfig JSON
    if (props.options?.HealthConfig) {
      try {
        const parsed = JSON.parse(props.options.HealthConfig);
        const cfg = {
          enabled: parsed.enabled ?? false,
          window_minutes: parsed.window_minutes ?? 30,
          min_confidence_sample: parsed.min_confidence_sample ?? 20,
        };
        setHealthConfig(cfg);
        setHealthConfigRow({ ...cfg });
      } catch (e) {
        // 解析失败使用默认值
      }
    }

    // 解析 CooldownConfig JSON
    if (props.options?.CooldownConfig) {
      try {
        const parsed = JSON.parse(props.options.CooldownConfig);
        const cfg = { ...defaultCooldownConfig, ...parsed };
        setCooldownConfig(cfg);
        setCooldownConfigRow({ ...cfg });
      } catch (e) {
        // 解析失败使用默认值
      }
    }
  }, [props.options]);

  return (
    <>
      <Spin spinning={loading}>
        <Form
          values={inputs}
          getFormApi={(formAPI) => (refForm.current = formAPI)}
          style={{ marginBottom: 15 }}
        >
          <Form.Section text={t('监控设置')}>
            <Row gutter={16}>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'monitor_setting.auto_test_channel_enabled'}
                  label={t('定时测试所有通道')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      'monitor_setting.auto_test_channel_enabled': value,
                    })
                  }
                />
              </Col>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.InputNumber
                  label={t('自动测试所有通道间隔时间')}
                  step={1}
                  min={1}
                  suffix={t('分钟')}
                  extraText={t('每隔多少分钟测试一次所有通道')}
                  placeholder={''}
                  field={'monitor_setting.auto_test_channel_minutes'}
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      'monitor_setting.auto_test_channel_minutes':
                        parseInt(value),
                    })
                  }
                />
              </Col>
            </Row>
            <Row gutter={16}>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.InputNumber
                  label={t('测试所有渠道的最长响应时间')}
                  step={1}
                  min={0}
                  suffix={t('秒')}
                  extraText={t(
                    '当运行通道全部测试时，超过此时间将自动禁用通道',
                  )}
                  placeholder={''}
                  field={'ChannelDisableThreshold'}
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      ChannelDisableThreshold: String(value),
                    })
                  }
                />
              </Col>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.InputNumber
                  label={t('额度提醒阈值')}
                  step={1}
                  min={0}
                  suffix={'Token'}
                  extraText={t('低于此额度时将发送邮件提醒用户')}
                  placeholder={''}
                  field={'QuotaRemindThreshold'}
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      QuotaRemindThreshold: String(value),
                    })
                  }
                />
              </Col>
            </Row>
            <Row gutter={16}>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'AutomaticDisableChannelEnabled'}
                  label={t('失败时自动禁用通道')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) => {
                    setInputs({
                      ...inputs,
                      AutomaticDisableChannelEnabled: value,
                    });
                  }}
                />
              </Col>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'AutomaticEnableChannelEnabled'}
                  label={t('成功时自动启用通道')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      AutomaticEnableChannelEnabled: value,
                    })
                  }
                />
              </Col>
            </Row>
            <Row gutter={16}>
              <Col xs={24} sm={16}>
                <HttpStatusCodeRulesInput
                  label={t('自动禁用状态码')}
                  placeholder={t('例如：401, 403, 429, 500-599')}
                  extraText={t(
                    '支持填写单个状态码或范围（含首尾），使用逗号分隔',
                  )}
                  field={'AutomaticDisableStatusCodes'}
                  onChange={(value) =>
                    setInputs({ ...inputs, AutomaticDisableStatusCodes: value })
                  }
                  parsed={parsedAutoDisableStatusCodes}
                  invalidText={t('自动禁用状态码格式不正确')}
                />
                <HttpStatusCodeRulesInput
                  label={t('自动重试状态码')}
                  placeholder={t('例如：401, 403, 429, 500-599')}
                  extraText={t(
                    '支持填写单个状态码或范围（含首尾），使用逗号分隔；504 和 524 始终不重试，不受此处配置影响',
                  )}
                  field={'AutomaticRetryStatusCodes'}
                  onChange={(value) =>
                    setInputs({ ...inputs, AutomaticRetryStatusCodes: value })
                  }
                  parsed={parsedAutoRetryStatusCodes}
                  invalidText={t('自动重试状态码格式不正确')}
                />
                <Form.TextArea
                  label={t('自动禁用关键词')}
                  placeholder={t('一行一个，不区分大小写')}
                  extraText={t(
                    '当上游通道返回错误中包含这些关键词时（不区分大小写），自动禁用通道',
                  )}
                  field={'AutomaticDisableKeywords'}
                  autosize={{ minRows: 6, maxRows: 12 }}
                  onChange={(value) =>
                    setInputs({ ...inputs, AutomaticDisableKeywords: value })
                  }
                />
              </Col>
            </Row>
            <Row>
              <Button size='default' onClick={onSubmit}>
                {t('保存监控设置')}
              </Button>
            </Row>
          </Form.Section>
        </Form>

        {/* 渠道健康度评分配置 */}
        <div style={{ marginTop: 24 }}>
          <Typography.Title heading={5} style={{ marginBottom: 16 }}>
            {t('渠道健康度评分')}
          </Typography.Title>
          <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginBottom: 16 }}>
            {t('启用后，系统会根据滑动窗口内的请求成功率计算每个渠道的健康度分数，并在渠道列表状态列中显示。低健康度渠道的路由权重将自动降低。')}
          </Typography.Text>
          <Row gutter={16} style={{ marginBottom: 12 }}>
            <Col xs={24} sm={12} md={8}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 16 }}>
                <Typography.Text strong>{t('启用健康度评分')}</Typography.Text>
                <Switch
                  checked={healthConfig.enabled}
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(v) => setHealthConfig({ ...healthConfig, enabled: v })}
                />
              </div>
            </Col>
          </Row>
          {healthConfig.enabled && (
            <Row gutter={16} style={{ marginBottom: 12 }}>
              <Col xs={24} sm={12} md={8}>
                <div style={{ marginBottom: 12 }}>
                  <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                    {t('统计窗口时长')}
                  </Typography.Text>
                  <InputNumber
                    value={healthConfig.window_minutes}
                    min={1}
                    max={1440}
                    step={5}
                    suffix={t('分钟')}
                    style={{ width: 200 }}
                    onChange={(v) => setHealthConfig({ ...healthConfig, window_minutes: v })}
                  />
                  <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                    {t('仅统计该时间范围内的请求结果')}
                  </Typography.Text>
                </div>
              </Col>
              <Col xs={24} sm={12} md={8}>
                <div style={{ marginBottom: 12 }}>
                  <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                    {t('最小置信样本数')}
                  </Typography.Text>
                  <InputNumber
                    value={healthConfig.min_confidence_sample}
                    min={1}
                    max={1000}
                    step={1}
                    suffix={t('次')}
                    style={{ width: 200 }}
                    onChange={(v) => setHealthConfig({ ...healthConfig, min_confidence_sample: v })}
                  />
                  <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                    {t('样本不足此数量时不调整权重，但仍会显示健康度')}
                  </Typography.Text>
                </div>
              </Col>
            </Row>
          )}
          <Row>
            <Button size='default' onClick={onSubmitHealthConfig}>
              {t('保存健康度设置')}
            </Button>
          </Row>
        </div>
        {/* 渠道冷却系统配置 */}
        <div style={{ marginTop: 24 }}>
          <Typography.Title heading={5} style={{ marginBottom: 16 }}>
            {t('渠道冷却系统')}
          </Typography.Title>
          <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginBottom: 16 }}>
            {t('启用后，渠道连续失败达到阈值将自动进入冷却期，冷却期内请求会自动跳过该渠道。支持基于 TTFB 的慢请求检测。')}
          </Typography.Text>
          <Row gutter={16} style={{ marginBottom: 12 }}>
            <Col xs={24} sm={8} md={6}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, marginBottom: 16 }}>
                <Typography.Text strong>{t('启用冷却系统')}</Typography.Text>
                <Switch
                  checked={cooldownConfig.enabled}
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(v) => setCooldownConfig({ ...cooldownConfig, enabled: v })}
                />
              </div>
            </Col>
            <Col xs={24} sm={8} md={6}>
              <div style={{ marginBottom: 12 }}>
                <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                  {t('失败阈值')}
                </Typography.Text>
                <InputNumber
                  value={cooldownConfig.fail_threshold}
                  min={1}
                  max={100}
                  step={1}
                  suffix={t('次')}
                  style={{ width: 160 }}
                  onChange={(v) => setCooldownConfig({ ...cooldownConfig, fail_threshold: v })}
                />
                <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                  {t('连续失败达到此次数后触发冷却')}
                </Typography.Text>
              </div>
            </Col>
            <Col xs={24} sm={8} md={6}>
              <div style={{ marginBottom: 12 }}>
                <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                  {t('慢请求阈值')}
                </Typography.Text>
                <InputNumber
                  value={cooldownConfig.slow_request_threshold_sec}
                  min={0}
                  max={600}
                  step={5}
                  suffix={t('秒')}
                  style={{ width: 160 }}
                  onChange={(v) => setCooldownConfig({ ...cooldownConfig, slow_request_threshold_sec: v })}
                />
                <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                  {t('TTFB 超过此时间视为失败，0=禁用')}
                </Typography.Text>
              </div>
            </Col>
          </Row>
          {cooldownConfig.enabled && (
            <>
              <Typography.Text strong style={{ display: 'block', marginBottom: 8 }}>
                {t('各类错误冷却时长')}
              </Typography.Text>
              <Row gutter={16} style={{ marginBottom: 12 }}>
                <Col xs={12} sm={8} md={4}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text size='small' style={{ display: 'block', marginBottom: 4 }}>
                      {t('认证错误')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.auth_cooldown_sec}
                      min={1} max={7200} step={10} suffix='s'
                      style={{ width: '100%' }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, auth_cooldown_sec: v })}
                    />
                  </div>
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text size='small' style={{ display: 'block', marginBottom: 4 }}>
                      {t('服务器错误')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.server_cooldown_sec}
                      min={1} max={7200} step={10} suffix='s'
                      style={{ width: '100%' }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, server_cooldown_sec: v })}
                    />
                  </div>
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text size='small' style={{ display: 'block', marginBottom: 4 }}>
                      {t('超时错误')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.timeout_cooldown_sec}
                      min={1} max={7200} step={10} suffix='s'
                      style={{ width: '100%' }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, timeout_cooldown_sec: v })}
                    />
                  </div>
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text size='small' style={{ display: 'block', marginBottom: 4 }}>
                      {t('限流错误')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.rate_limit_cooldown_sec}
                      min={1} max={7200} step={10} suffix='s'
                      style={{ width: '100%' }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, rate_limit_cooldown_sec: v })}
                    />
                  </div>
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text size='small' style={{ display: 'block', marginBottom: 4 }}>
                      {t('软错误')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.soft_error_cooldown_sec}
                      min={1} max={7200} step={10} suffix='s'
                      style={{ width: '100%' }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, soft_error_cooldown_sec: v })}
                    />
                  </div>
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text size='small' style={{ display: 'block', marginBottom: 4 }}>
                      {t('慢请求')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.slow_cooldown_sec}
                      min={1} max={7200} step={10} suffix='s'
                      style={{ width: '100%' }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, slow_cooldown_sec: v })}
                    />
                  </div>
                </Col>
              </Row>
              <Row gutter={16} style={{ marginBottom: 12 }}>
                <Col xs={24} sm={8} md={6}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                      {t('最大冷却时长')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.max_cooldown_sec}
                      min={10} max={86400} step={60}
                      suffix={t('秒')}
                      style={{ width: 200 }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, max_cooldown_sec: v })}
                    />
                    <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                      {t('指数退避的上限')}
                    </Typography.Text>
                  </div>
                </Col>
                <Col xs={24} sm={8} md={6}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                      {t('最小冷却时长')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.min_cooldown_sec}
                      min={1} max={600} step={5}
                      suffix={t('秒')}
                      style={{ width: 200 }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, min_cooldown_sec: v })}
                    />
                    <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                      {t('指数退避的下限')}
                    </Typography.Text>
                  </div>
                </Col>
                <Col xs={24} sm={8} md={6}>
                  <div style={{ marginBottom: 12 }}>
                    <Typography.Text strong style={{ display: 'block', marginBottom: 4 }}>
                      {t('自动禁用阈值')}
                    </Typography.Text>
                    <InputNumber
                      value={cooldownConfig.auto_ban_after_cooldowns}
                      min={0} max={100} step={1}
                      suffix={t('次')}
                      style={{ width: 200 }}
                      onChange={(v) => setCooldownConfig({ ...cooldownConfig, auto_ban_after_cooldowns: v })}
                    />
                    <Typography.Text type='tertiary' size='small' style={{ display: 'block', marginTop: 4 }}>
                      {t('冷却达到此次数后自动禁用渠道，0=不自动禁用')}
                    </Typography.Text>
                  </div>
                </Col>
              </Row>
            </>
          )}
          <Row>
            <Button size='default' onClick={onSubmitCooldownConfig}>
              {t('保存冷却配置')}
            </Button>
          </Row>
        </div>
      </Spin>
    </>
  );
}
