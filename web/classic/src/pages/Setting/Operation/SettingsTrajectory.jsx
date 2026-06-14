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
import {
  Banner,
  Button,
  Col,
  Descriptions,
  Form,
  Row,
  Select,
  Space,
  Spin,
  Typography,
} from '@douyinfe/semi-ui';
import {
  compareObjects,
  API,
  showError,
  showSuccess,
  showWarning,
} from '../../../helpers';
import { useTranslation } from 'react-i18next';

export default function SettingsTrajectory(props) {
  const { t } = useTranslation();
  const [loading, setLoading] = useState(false);
  const [statsLoading, setStatsLoading] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [stats, setStats] = useState(null);
  const [exportResult, setExportResult] = useState(null);
  const [modelOptions, setModelOptions] = useState([]);
  const [inputs, setInputs] = useState({
    trajectory_collection_enabled: false,
    trajectory_admin_only: true,
    trajectory_collect_all_models: false,
    trajectory_allowed_models: '',
    trajectory_allowed_efforts: '',
    trajectory_auto_pack_enabled: false,
    trajectory_inject_enabled: false,
  });
  const refForm = useRef();
  const [inputsRow, setInputsRow] = useState(inputs);

  const csvToArr = (s) =>
    s
      ? String(s)
          .split(',')
          .map((x) => x.trim())
          .filter(Boolean)
      : [];

  async function fetchModels() {
    const collected = new Set();
    // 1) 渠道实际启用的模型（abilities）
    try {
      const res = await API.get('/api/channel/models_enabled');
      const { success, data } = res.data || {};
      if (success && Array.isArray(data)) {
        data.forEach((m) => {
          const s = (typeof m === 'string' ? m : m.id || '').trim();
          if (s) collected.add(s);
        });
      }
    } catch (e) {
      /* 静默 */
    }
    // 2) 兜底：用户可见模型（模型广场，channelId2Models 扁平化）
    if (collected.size === 0) {
      try {
        const res = await API.get('/api/models');
        const { success, data } = res.data || {};
        if (success && data && typeof data === 'object') {
          Object.values(data).forEach((arr) => {
            if (Array.isArray(arr)) {
              arr.forEach((m) => {
                const s = String(m).trim();
                if (s) collected.add(s);
              });
            }
          });
        }
      } catch (e) {
        /* 静默 */
      }
    }
    // 3) 再兜底：静态预置目录
    if (collected.size === 0) {
      try {
        const res = await API.get('/api/channel/models');
        const { data } = res.data || {};
        if (Array.isArray(data)) {
          data.forEach((m) => {
            const s = (m.id || '').trim();
            if (s) collected.add(s);
          });
        }
      } catch (e) {
        /* 静默 */
      }
    }
    // 当前已选但不在列表里的值也补进选项，避免显示丢失
    csvToArr(inputs.trajectory_allowed_models).forEach((s) => collected.add(s));
    setModelOptions(
      Array.from(collected).map((id) => ({ key: id, label: id, value: id })),
    );
  }

  function onSubmit() {
    const updateArray = compareObjects(inputs, inputsRow);
    if (!updateArray.length) return showWarning(t('你似乎并没有修改什么'));
    const requestQueue = updateArray.map((item) => {
      let value = '';
      if (typeof inputs[item.key] === 'boolean') {
        value = String(inputs[item.key]);
      } else {
        value = inputs[item.key];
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

  async function fetchStats() {
    setStatsLoading(true);
    try {
      const res = await API.get('/api/trajectory/stats');
      const { success, data } = res.data;
      if (success) {
        setStats(data);
      }
    } catch (e) {
      // 静默
    } finally {
      setStatsLoading(false);
    }
  }

  async function onExport() {
    setExporting(true);
    setExportResult(null);
    try {
      const res = await API.post('/api/trajectory/export');
      const { success, message, data } = res.data;
      if (success) {
        setExportResult(data);
        showSuccess(t('导出完成'));
        fetchStats();
      } else {
        showError(message || t('导出失败'));
      }
    } catch (e) {
      showError(t('导出失败，请重试'));
    } finally {
      setExporting(false);
    }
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
  }, [props.options]);

  useEffect(() => {
    fetchStats();
    fetchModels();
  }, []);

  return (
    <>
      <Spin spinning={loading}>
        <Form
          values={inputs}
          getFormApi={(formAPI) => (refForm.current = formAPI)}
          style={{ marginBottom: 15 }}
        >
          <Form.Section text={t('轨迹采集设置')}>
            <Banner
              type='info'
              description={t(
                '在转发 Claude 原生请求时旁路采集命中条件的完整请求/响应并落盘，事后可导出交付。默认全部关闭，开启前请确认采集目录磁盘空间。落盘目录由环境变量 TRAJECTORY_DIR 控制（默认 /data/trajectories）。',
              )}
              closeIcon={null}
              style={{ marginBottom: 12 }}
            />
            <Row gutter={16}>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'trajectory_collection_enabled'}
                  label={t('启用轨迹采集（总开关）')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({ ...inputs, trajectory_collection_enabled: value })
                  }
                />
              </Col>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'trajectory_admin_only'}
                  label={t('仅采集管理员请求')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({ ...inputs, trajectory_admin_only: value })
                  }
                />
              </Col>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'trajectory_collect_all_models'}
                  label={t('采集所有模型')}
                  extraText={t('关闭时仅采集下方模型列表')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      trajectory_collect_all_models: value,
                    })
                  }
                />
              </Col>
            </Row>
            <Row gutter={16}>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'trajectory_auto_pack_enabled'}
                  label={t('即时分段打包（客户1）')}
                  extraText={t('opus-4-6 + end_turn 自动打 zip')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({
                      ...inputs,
                      trajectory_auto_pack_enabled: value,
                    })
                  }
                />
              </Col>
              <Col xs={24} sm={12} md={8} lg={8} xl={8}>
                <Form.Switch
                  field={'trajectory_inject_enabled'}
                  label={t('请求注入（改写出站请求）')}
                  extraText={t('thinking 锁定 + 总结引导，默认关')}
                  size='default'
                  checkedText='｜'
                  uncheckedText='〇'
                  onChange={(value) =>
                    setInputs({ ...inputs, trajectory_inject_enabled: value })
                  }
                />
              </Col>
            </Row>
            <Row gutter={16}>
              <Col xs={24} sm={24} md={12} lg={12} xl={12}>
                <div
                  style={{ marginBottom: 4, fontWeight: 600, fontSize: 14 }}
                >
                  {t('采集模型列表')}
                </div>
                <Select
                  multiple
                  filter
                  allowCreate
                  defaultActiveFirstOption={false}
                  style={{ width: '100%' }}
                  placeholder={t('从可用模型中勾选，或输入回车添加自定义')}
                  optionList={modelOptions}
                  value={csvToArr(inputs.trajectory_allowed_models)}
                  onChange={(vals) =>
                    setInputs({
                      ...inputs,
                      trajectory_allowed_models: (vals || []).join(','),
                    })
                  }
                />
                <div
                  style={{
                    marginTop: 4,
                    color: 'var(--semi-color-text-2)',
                    fontSize: 12,
                  }}
                >
                  {t('从可用模型勾选，子串匹配。仅"采集所有模型"关闭时生效')}
                </div>
              </Col>
              <Col xs={24} sm={24} md={12} lg={12} xl={12}>
                <Form.TextArea
                  label={t('effort 白名单（仅客户1打包用）')}
                  extraText={t('英文逗号分隔，如 high,xhigh,max')}
                  placeholder={'high,xhigh,max'}
                  field={'trajectory_allowed_efforts'}
                  onChange={(value) =>
                    setInputs({ ...inputs, trajectory_allowed_efforts: value })
                  }
                  style={{ fontFamily: 'JetBrains Mono, Consolas' }}
                  autosize={{ minRows: 2, maxRows: 6 }}
                />
              </Col>
            </Row>
            <Row>
              <Button size='default' onClick={onSubmit}>
                {t('保存轨迹采集设置')}
              </Button>
            </Row>
          </Form.Section>

          <Form.Section text={t('采集统计与导出')}>
            <Space style={{ marginBottom: 12 }}>
              <Button
                size='default'
                loading={statsLoading}
                onClick={fetchStats}
              >
                {t('刷新统计')}
              </Button>
              <Button
                size='default'
                type='primary'
                loading={exporting}
                onClick={onExport}
              >
                {t('导出会话 JSONL（客户2）')}
              </Button>
            </Space>
            {stats ? (
              <Descriptions
                align='center'
                size='small'
                data={[
                  { key: t('采集开启'), value: String(!!stats.enabled) },
                  { key: t('落盘目录'), value: stats.dir || '-' },
                  { key: t('已落盘 call'), value: String(stats.saved ?? 0) },
                  {
                    key: t('磁盘 session 数'),
                    value: String(stats.disk_session_count ?? 0),
                  },
                  {
                    key: t('磁盘 call 数'),
                    value: String(stats.disk_call_count ?? 0),
                  },
                  {
                    key: t('拒收总数'),
                    value: String(stats.rejected_total ?? 0),
                  },
                  {
                    key: t('已打包段数'),
                    value: String(stats.sellable_count ?? 0),
                  },
                  {
                    key: t('打包开启'),
                    value: String(!!stats.pack_enabled),
                  },
                ]}
              />
            ) : (
              <Typography.Text type='tertiary'>
                {t('暂无统计数据')}
              </Typography.Text>
            )}
            {exportResult ? (
              <Banner
                type='success'
                style={{ marginTop: 12 }}
                closeIcon={null}
                description={
                  <Space vertical align='start' spacing={2}>
                    <Typography.Text>
                      {t('批次')}: {exportResult.batch}
                    </Typography.Text>
                    <Typography.Text>
                      {t('导出')}: {exportResult.exported} / {t('拒收')}:{' '}
                      {exportResult.rejected} / {t('call 数')}:{' '}
                      {exportResult.call_count}
                    </Typography.Text>
                    <Typography.Text>
                      {t('zip 路径')}: {exportResult.zip_path}
                    </Typography.Text>
                  </Space>
                }
              />
            ) : null}
          </Form.Section>
        </Form>
      </Spin>
    </>
  );
}
