import React, { useState } from 'react';
import { NavBar, Tabs, Card, Tag, Space, Button } from 'antd-mobile';

export default function MobileCompanion() {
  const [act, setAct] = useState('act1');
  return (
    <div style={{ minHeight: '100vh', background: '#0b1020', color: '#fff' }}>
      <NavBar back={null}>RA3·MolStudio 课堂伴侣</NavBar>
      <Tabs activeKey={act} onChange={setAct}>
        <Tabs.Tab title="双速演化" key="act1" />
        <Tabs.Tab title="5DXL叠合" key="act2" />
        <Tabs.Tab title="T6P口袋" key="act3" />
        <Tabs.Tab title="D110E/A335T" key="act4" />
      </Tabs>
      <div style={{ padding: 12 }}>
        <Card title="玉米 RAMOSA3 (Q1W5S8) 核心参数">
          <Space wrap>
            <Tag color="primary">HAD核心 pLDDT 91.61</Tag>
            <Tag color="warning">N端IDR 47.90</Tag>
            <Tag color="success">T6P ΔG -8.09 kcal/mol</Tag>
            <Tag color="danger">5DXL RMSD 2.18 Å</Tag>
          </Space>
          <Button block color="primary" style={{ marginTop: 12 }}>开启 Galacean WebXR 桌面预览</Button>
        </Card>
      </div>
    </div>
  );
}
