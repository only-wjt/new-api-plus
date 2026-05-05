/*
Copyright (C) 2025 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.
*/

import React, { useEffect, useState } from 'react';
import { Card, Spin, Tabs, TabPane } from '@douyinfe/semi-ui';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Bell,
  History,
  Layers,
  Settings as SettingsIcon,
  Server,
} from 'lucide-react';
import SettingsMonitorAlert from '../Setting/Operation/SettingsMonitorAlert';
import MonitorOverview from './components/MonitorOverview';
import ChannelStability from './components/ChannelStability';
import GroupStability from './components/GroupStability';
import AlertHistory from './components/AlertHistory';
import { API, showError } from '../../helpers';

const MonitorAlertPage = () => {
  const { t } = useTranslation();
  const [activeTab, setActiveTab] = useState('overview');
  const [inputs, setInputs] = useState({});
  const [loading, setLoading] = useState(false);

  const getOptions = async () => {
    try {
      const res = await API.get('/api/option/');
      const { success, message, data } = res.data;
      if (success) {
        const newInputs = {};
        data.forEach((item) => {
          newInputs[item.key] = item.value;
        });
        setInputs(newInputs);
      } else {
        showError(message);
      }
    } catch (error) {
      showError(t('加载配置失败'));
    }
  };

  const onRefresh = async () => {
    try {
      setLoading(true);
      await getOptions();
    } catch (error) {
      showError(t('刷新失败'));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    onRefresh();
  }, []);

  return (
    <div className='mt-[60px] px-2'>
      <Spin spinning={loading} size='large'>
        <Card>
          <Tabs
            type='card'
            activeKey={activeTab}
            onChange={(key) => setActiveTab(key)}
          >
            <TabPane
              tab={
                <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
                  <Activity size={16} />
                  {t('概览')}
                </span>
              }
              itemKey='overview'
            >
              {activeTab === 'overview' && <MonitorOverview />}
            </TabPane>
            <TabPane
              tab={
                <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
                  <Server size={16} />
                  {t('渠道稳定性')}
                </span>
              }
              itemKey='channel'
            >
              {activeTab === 'channel' && <ChannelStability />}
            </TabPane>
            <TabPane
              tab={
                <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
                  <Layers size={16} />
                  {t('分组稳定性')}
                </span>
              }
              itemKey='group'
            >
              {activeTab === 'group' && <GroupStability />}
            </TabPane>
            <TabPane
              tab={
                <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
                  <History size={16} />
                  {t('告警历史')}
                </span>
              }
              itemKey='history'
            >
              {activeTab === 'history' && <AlertHistory />}
            </TabPane>
            <TabPane
              tab={
                <span style={{ display: 'flex', alignItems: 'center', gap: '5px' }}>
                  <SettingsIcon size={16} />
                  {t('配置')}
                </span>
              }
              itemKey='config'
            >
              {activeTab === 'config' && (
                <SettingsMonitorAlert options={inputs} refresh={onRefresh} />
              )}
            </TabPane>
          </Tabs>
        </Card>
      </Spin>
    </div>
  );
};

export default MonitorAlertPage;
