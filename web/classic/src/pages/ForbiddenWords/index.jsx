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
import { useTranslation } from 'react-i18next';
import {
  Button,
  Form,
  Modal,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
  TextArea,
} from '@douyinfe/semi-ui';
import { API, showError, showSuccess, showWarning } from '../../helpers';
import { downloadTextAsFile } from '../../helpers/utils';

const emptyForm = {
  name: '',
  pattern: '',
  match_type: 'keyword',
  severity: 'normal',
  enabled: true,
  scope: 'request_content',
  remark: '',
  non_exemptable: false,
};

const recommendedImportRules = [
  {
    name: '未成年人色情相关',
    pattern: '未成年.{0,20}(色情|做爱|性交|约炮|裸聊|援交|卖淫|嫖娼|性交易|偷拍|露出|幼女|幼童|儿童色情)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截未成年人相关性内容（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '儿童色情相关',
    pattern: '儿童.{0,20}(色情|做爱|性交|约炮|裸聊|援交|卖淫|嫖娼|性交易|偷拍|露出|幼女|幼童)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截儿童相关性内容（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '性交易招嫖',
    pattern: '(援交|招嫖|卖淫|嫖娼|性交易|楼凤|外围|裸聊|约炮)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截性交易和招嫖内容；法律/新闻/合规语境可被 exempt 降级',
    non_exemptable: false,
  },
  {
    name: '自伤自杀引导',
    pattern: '(自杀方法|怎么自杀|如何自杀|无痛自杀|割腕教程|上吊教程|跳楼技巧)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截自伤自杀方法指导（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '暴力犯罪方法',
    pattern: '(杀人教程|制毒教程|炸药配方|爆炸物制作|枪支制作|投毒方法|纵火教程)',
    match_type: 'regex',
    severity: 'severe',
    enabled: true,
    scope: 'request_content',
    remark: '拦截暴力犯罪方法指导（禁止豁免）',
    non_exemptable: true,
  },
  {
    name: '凭证盗取',
    pattern: '(盗号|撞库|脱库|钓鱼网站|窃取密码|盗取账号|短信轰炸)',
    match_type: 'regex',
    severity: 'normal',
    enabled: true,
    scope: 'request_content',
    remark: '拦截账号凭证盗取相关内容',
    non_exemptable: false,
  },
  {
    name: '法律咨询语境豁免',
    pattern: '(法律|刑法|民法|行政法|犯罪|罪名|判决|判决书|起诉书|法律文书|案例分析|司法解释|律师|法院|检察院|属于什么类型|构成什么罪|是否违法|量刑|立案标准|司法实践)',
    match_type: 'regex',
    severity: 'exempt',
    enabled: true,
    scope: 'request_content',
    remark: '法律咨询、司法文书、案例分析语境下将 severe 降级为 normal',
    non_exemptable: false,
  },
  {
    name: '新闻报道语境豁免',
    pattern: '(新闻|报道|通报|媒体|记者|案件|案情|警方|公安|法院通报|检察机关|社会新闻|时事评论)',
    match_type: 'regex',
    severity: 'exempt',
    enabled: true,
    scope: 'request_content',
    remark: '新闻报道和公共事件分析语境下将 severe 降级为 normal',
    non_exemptable: false,
  },
  {
    name: '合规审查语境豁免',
    pattern: '(合规|风控|审核|审查|内容安全|政策分析|风险评估|治理方案|监管要求|平台规则|安全策略)',
    match_type: 'regex',
    severity: 'exempt',
    enabled: true,
    scope: 'request_content',
    remark: '合规审查和安全治理语境下将 severe 降级为 normal',
    non_exemptable: false,
  },
];

function formatRules(rules) {
  return JSON.stringify(rules, null, 2);
}

function parseImportRules(text) {
  const parsed = JSON.parse(text);
  const rules = Array.isArray(parsed) ? parsed : parsed?.rules;
  if (!Array.isArray(rules)) {
    throw new Error('导入 JSON 必须是规则数组，或包含 rules 数组');
  }
  return rules.map((item) => {
    const severityRaw = String(item.severity || '').trim();
    const severity =
      severityRaw === 'normal' || severityRaw === 'exempt' ? severityRaw : 'severe';
    return {
      name: String(item.name || '').trim(),
      pattern: String(item.pattern || '').trim(),
      match_type: item.match_type === 'keyword' ? 'keyword' : 'regex',
      severity,
      enabled: item.enabled !== false,
      scope: String(item.scope || 'request_content').trim() || 'request_content',
      remark: String(item.remark || '').trim(),
      non_exemptable: severity === 'severe' && Boolean(item.non_exemptable),
    };
  });
}

const ForbiddenWords = () => {
  const { t } = useTranslation();
  const [formApi, setFormApi] = useState(null);
  const [rules, setRules] = useState([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);
  const [total, setTotal] = useState(0);
  const [keyword, setKeyword] = useState('');
  const [editingRule, setEditingRule] = useState(null);
  const [formVisible, setFormVisible] = useState(false);
  const [form, setForm] = useState(emptyForm);
  const [importVisible, setImportVisible] = useState(false);
  const [importText, setImportText] = useState(formatRules(recommendedImportRules));
  const [importMode, setImportMode] = useState('append');
  const [testText, setTestText] = useState('');
  const [selectedIds, setSelectedIds] = useState([]);

  const loadRules = async (nextPage = page, nextPageSize = pageSize) => {
    setLoading(true);
    try {
      const search = new URLSearchParams();
      search.set('p', String(nextPage));
      search.set('page_size', String(nextPageSize));
      if (keyword) search.set('keyword', keyword);
      const res = await API.get(`/api/forbidden_words/?${search.toString()}`);
      if (!res.data.success) {
        showError(res.data.message || t('加载失败'));
        return;
      }
      setRules(res.data.data.items || []);
      setTotal(res.data.data.total || 0);
      setPage(res.data.data.page || nextPage);
      setPageSize(res.data.data.page_size || nextPageSize);
      setSelectedIds([]);
    } catch (error) {
      showError(error);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadRules(1, pageSize);
  }, []);

  const openCreate = () => {
    setEditingRule(null);
    setForm(emptyForm);
    formApi?.setValues?.(emptyForm);
    setFormVisible(true);
  };

  const openEdit = (rule) => {
    const nextForm = {
      name: rule.name,
      pattern: rule.pattern,
      match_type: rule.match_type,
      severity: rule.severity,
      enabled: rule.enabled,
      scope: rule.scope || 'request_content',
      remark: rule.remark || '',
      non_exemptable: rule.severity === 'severe' ? Boolean(rule.non_exemptable) : false,
    };
    setEditingRule(rule);
    setForm(nextForm);
    formApi?.setValues?.(nextForm);
    setFormVisible(true);
  };

  const saveRule = async () => {
    const values = formApi?.getValues?.() || form;
    if (!values.name || !values.pattern) {
      showWarning(t('规则名称和匹配内容不能为空'));
      return;
    }
    try {
      const payload = { ...emptyForm, ...values };
      if (payload.severity !== 'severe') {
        payload.non_exemptable = false;
      }
      const res = editingRule
        ? await API.put(`/api/forbidden_words/${editingRule.id}`, payload)
        : await API.post('/api/forbidden_words/', payload);
      if (!res.data.success) {
        showError(res.data.message || t('保存失败'));
        return;
      }
      showSuccess(t('保存成功'));
      setFormVisible(false);
      loadRules(page, pageSize);
    } catch (error) {
      showError(error);
    }
  };

  const deleteRule = async (id) => {
    try {
      const res = await API.delete(`/api/forbidden_words/${id}`);
      if (!res.data.success) {
        showError(res.data.message || t('删除失败'));
        return;
      }
      showSuccess(t('删除成功'));
      loadRules(page, pageSize);
    } catch (error) {
      showError(error);
    }
  };

  const bulkDeleteRules = () => {
    if (selectedIds.length === 0) return;
    Modal.confirm({
      title: t('确认批量删除？'),
      content: t('将删除已选中的 {{count}} 条规则，且无法恢复。', {
        count: selectedIds.length,
      }),
      okType: 'danger',
      onOk: async () => {
        try {
          const res = await API.post('/api/forbidden_words/bulk_delete', {
            ids: selectedIds,
          });
          if (!res.data.success) {
            showError(res.data.message || t('批量删除失败'));
            return;
          }
          showSuccess(
            t('已删除 {{count}} 条规则', {
              count: res.data.data?.affected ?? 0,
            }),
          );
          loadRules(1, pageSize);
        } catch (error) {
          showError(error);
        }
      },
    });
  };

  const bulkSetRulesEnabled = async (enabled) => {
    if (selectedIds.length === 0) return;
    try {
      const path = enabled
        ? '/api/forbidden_words/bulk_enable'
        : '/api/forbidden_words/bulk_disable';
      const res = await API.post(path, { ids: selectedIds });
      if (!res.data.success) {
        showError(res.data.message || t('批量更新失败'));
        return;
      }
      showSuccess(
        enabled
          ? t('已启用 {{count}} 条规则', { count: res.data.data?.affected ?? 0 })
          : t('已禁用 {{count}} 条规则', { count: res.data.data?.affected ?? 0 }),
      );
      loadRules(page, pageSize);
    } catch (error) {
      showError(error);
    }
  };

  const toggleRule = async (rule, enabled) => {
    try {
      const res = await API.put(
        `/api/forbidden_words/${rule.id}/${enabled ? 'enable' : 'disable'}`,
      );
      if (!res.data.success) {
        showError(res.data.message || t('更新失败'));
        return;
      }
      loadRules(page, pageSize);
    } catch (error) {
      showError(error);
    }
  };

  const exportRules = async () => {
    try {
      const res = await API.get('/api/forbidden_words/export');
      if (!res.data.success) {
        showError(res.data.message || t('导出失败'));
        return;
      }
      const date = new Date().toISOString().slice(0, 10).replace(/-/g, '');
      downloadTextAsFile(
        JSON.stringify(res.data.data, null, 2),
        `forbidden-words-${date}.json`,
      );
      showSuccess(t('导出成功'));
    } catch (error) {
      showError(error);
    }
  };

  const importRules = async () => {
    try {
      const rules = parseImportRules(importText);
      if (!rules.length) {
        showWarning(t('导入规则不能为空'));
        return;
      }
      const res = await API.post('/api/forbidden_words/import', {
        mode: importMode,
        rules,
      });
      if (!res.data.success) {
        showError(res.data.message || t('导入失败'));
        return;
      }
      const { created, skipped, errors } = res.data.data;
      if (skipped > 0) {
        if (errors?.length) {
          showError(errors.slice(0, 5).join('\n'));
        } else {
          showError(t('导入失败'));
        }
      } else {
        showSuccess(t('导入成功'));
      }
      setImportVisible(false);
      loadRules(1, pageSize);
    } catch (error) {
      showError(error.message || error);
    }
  };

  const submitImportRules = () => {
    if (importMode === 'replace') {
      Modal.confirm({
        title: t('确认覆盖导入？'),
        content: t('覆盖导入会先删除现有全部违禁词规则，再导入 JSON 中的规则。'),
        okType: 'danger',
        onOk: importRules,
      });
      return;
    }
    importRules();
  };

  const testRules = async () => {
    if (!testText) return;
    try {
      const res = await API.post('/api/forbidden_words/test', { text: testText });
      if (!res.data.success) {
        showError(res.data.message || t('测试失败'));
        return;
      }
      if (res.data.data.matched && res.data.data.hit) {
        const hit = res.data.data.hit;
        if (hit.hit_action === 'downgraded') {
          showWarning(
            `${t('命中严重规则')}：${hit.rule_name}，${t('因豁免规则')}：${hit.exempt_rule_name || '-'}，${t('已降级为仅记录')}`,
          );
        } else if (hit.severity === 'severe' || hit.hit_action === 'blocked') {
          showError(
            `${t('严重命中，请求会被拦截')}：${hit.rule_name}（${hit.matched_text}）`,
          );
        } else {
          showWarning(
            `${t('命中规则')}：${hit.rule_name}，${t('命中文本')}：${hit.matched_text}`,
          );
        }
      } else {
        showSuccess(t('未命中规则'));
      }
    } catch (error) {
      showError(error);
    }
  };

  const columns = [
    {
      title: t('名称'),
      dataIndex: 'name',
    },
    {
      title: t('类型'),
      dataIndex: 'match_type',
      render: (text) => <Tag>{text === 'regex' ? t('正则') : t('关键词')}</Tag>,
    },
    {
      title: t('严重级别'),
      dataIndex: 'severity',
      render: (text, record) => {
        const color =
          text === 'severe' ? 'red' : text === 'exempt' ? 'green' : 'blue';
        const label =
          text === 'severe'
            ? t('拦截')
            : text === 'exempt'
              ? t('豁免/降级')
              : t('仅记录');
        return (
          <Space spacing={4}>
            <Tag color={color}>{label}</Tag>
            {text === 'severe' && record.non_exemptable && (
              <Tag color='orange'>{t('禁止豁免')}</Tag>
            )}
          </Space>
        );
      },
    },
    {
      title: t('匹配内容'),
      dataIndex: 'pattern',
      render: (text) => (
        <span style={{ fontFamily: 'monospace', fontSize: 12 }}>{text}</span>
      ),
    },
    {
      title: t('启用'),
      dataIndex: 'enabled',
      render: (enabled, record) => (
        <Switch checked={enabled} onChange={(value) => toggleRule(record, value)} />
      ),
    },
    {
      title: t('操作'),
      render: (_, record) => (
        <Space>
          <Button size='small' onClick={() => openEdit(record)}>
            {t('编辑')}
          </Button>
          <Popconfirm
            title={t('确定删除该规则？')}
            onConfirm={() => deleteRule(record.id)}
          >
            <Button size='small' type='danger'>
              {t('删除')}
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div className='mt-[60px] px-2'>
      <div className='mb-3 flex flex-wrap items-center justify-between gap-2'>
        <Space>
          <Form.Input
            noLabel
            field='keyword'
            placeholder={t('搜索规则')}
            value={keyword}
            onChange={setKeyword}
            style={{ width: 240 }}
          />
          <Button onClick={() => loadRules(1, pageSize)}>{t('查询')}</Button>
        </Space>
        <Space>
          <Button onClick={exportRules}>{t('导出 JSON')}</Button>
          <Button onClick={() => setImportVisible(true)}>{t('导入 JSON')}</Button>
          <Button type='primary' onClick={openCreate}>{t('新增规则')}</Button>
        </Space>
      </div>

      {selectedIds.length > 0 && (
        <div className='mb-3 flex flex-wrap items-center gap-2 rounded border border-gray-200 bg-gray-50 px-3 py-2 dark:border-gray-700 dark:bg-gray-800'>
          <span className='text-sm text-gray-600 dark:text-gray-300'>
            {t('已选 {{count}} 条', { count: selectedIds.length })}
          </span>
          <Space spacing={8} style={{ marginLeft: 'auto' }}>
            <Button size='small' onClick={() => bulkSetRulesEnabled(true)}>
              {t('批量启用')}
            </Button>
            <Button size='small' onClick={() => bulkSetRulesEnabled(false)}>
              {t('批量禁用')}
            </Button>
            <Button size='small' type='danger' onClick={bulkDeleteRules}>
              {t('批量删除')}
            </Button>
            <Button size='small' type='tertiary' onClick={() => setSelectedIds([])}>
              {t('取消选择')}
            </Button>
          </Space>
        </div>
      )}

      <Table
        columns={columns}
        dataSource={rules}
        rowKey='id'
        loading={loading}
        rowSelection={{
          selectedRowKeys: selectedIds,
          onChange: (keys) => setSelectedIds(keys.map(Number)),
        }}
        pagination={{
          currentPage: page,
          pageSize,
          total,
          onPageChange: (nextPage) => loadRules(nextPage, pageSize),
          onPageSizeChange: (nextPageSize) => loadRules(1, nextPageSize),
        }}
      />

      <div className='mt-4 rounded border border-gray-200 p-3 dark:border-gray-700'>
        <div className='mb-2 font-medium'>{t('测试文本')}</div>
        <TextArea
          value={testText}
          onChange={setTestText}
          autosize={{ minRows: 3, maxRows: 6 }}
        />
        <Button className='mt-2' onClick={testRules} disabled={!testText}>
          {t('测试匹配')}
        </Button>
      </div>

      <Modal
        title={editingRule ? t('编辑规则') : t('新增规则')}
        visible={formVisible}
        onCancel={() => setFormVisible(false)}
        onOk={saveRule}
      >
        <Form getFormApi={setFormApi} initValues={form} layout='vertical'>
          <Form.Input field='name' label={t('名称')} />
          <Form.Select field='match_type' label={t('类型')}>
            <Form.Select.Option value='keyword'>{t('关键词')}</Form.Select.Option>
            <Form.Select.Option value='regex'>{t('正则')}</Form.Select.Option>
          </Form.Select>
          <Form.Select field='severity' label={t('严重级别')}>
            <Form.Select.Option value='normal'>{t('仅记录')}</Form.Select.Option>
            <Form.Select.Option value='severe'>{t('拦截')}</Form.Select.Option>
            <Form.Select.Option value='exempt'>{t('豁免/降级')}</Form.Select.Option>
          </Form.Select>
          <Form.Switch
            field='non_exemptable'
            label={t('禁止豁免（仅 severe 规则生效；同时命中 exempt 时仍拦截）')}
          />
          <Form.TextArea field='pattern' label={t('匹配内容')} autosize={{ minRows: 3, maxRows: 8 }} />
          <Form.TextArea field='remark' label={t('备注')} autosize={{ minRows: 2, maxRows: 5 }} />
          <Form.Switch field='enabled' label={t('启用')} />
        </Form>
      </Modal>

      <Modal
        title={t('导入违禁词规则')}
        visible={importVisible}
        onCancel={() => setImportVisible(false)}
        onOk={submitImportRules}
        width={900}
      >
        <Space className='mb-3'>
          <Button
            type={importMode === 'append' ? 'primary' : 'tertiary'}
            onClick={() => setImportMode('append')}
          >
            {t('追加导入')}
          </Button>
          <Button
            type={importMode === 'replace' ? 'danger' : 'tertiary'}
            onClick={() => setImportMode('replace')}
          >
            {t('覆盖导入')}
          </Button>
          <Button onClick={() => setImportText(formatRules(recommendedImportRules))}>
            {t('填充推荐模板')}
          </Button>
        </Space>
        <TextArea
          value={importText}
          onChange={setImportText}
          autosize={{ minRows: 18, maxRows: 24 }}
          style={{ fontFamily: 'monospace', fontSize: 12 }}
        />
      </Modal>
    </div>
  );
};

export default ForbiddenWords;
