import React, { useEffect, useRef, useState } from 'react';
import { WebGLEngine, Camera, DirectLight, Color } from '@galacean/engine';
import { ConfigProvider, Layout, Card, Input, Button, Tag, Upload, Space, Segmented, theme, message } from 'antd';
import { Connector, ConnectButton } from '@ant-design/web3';
import QueueAnim from 'rc-queue-anim';

const { Header, Sider, Content } = Layout;

export default function StudioPage() {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [structureId, setStructureId] = useState('AF-Q1W5S8-F1');
  const [mode, setMode] = useState<'pLDDT' | 'Pocket' | 'Superposition'>('pLDDT');
  const [pmlInput, setPmlInput] = useState('select motif1, resi 108-112; color magenta, motif1');
  const [snapshotHash, setSnapshotHash] = useState<string>('');

  useEffect(() => {
    let engine: WebGLEngine | null = null;
    (async () => {
      if (!canvasRef.current) return;
      engine = await WebGLEngine.create({ canvas: canvasRef.current });
      engine.canvas.resizeByClientSize();
      const scene = engine.sceneManager.activeScene;
      scene.background.solidColor = new Color(0.04, 0.06, 0.11, 1);
      const root = scene.createRootEntity('MolRoot');
      const cam = root.createChild('Camera');
      cam.addComponent(Camera);
      cam.transform.setPosition(0, 0, 56);
      const light = root.createChild('KeyLight');
      light.addComponent(DirectLight).intensity = 1.25;
      engine.run();
    })();
    return () => engine?.destroy();
  }, []);

  const runPyMOL = async () => {
    const res = await fetch('/api/v1/pymol/compile', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ script: pmlInput }),
    }).then((r) => r.json());
    message.success(`PyMOL 编译成功：已下发 ${res.actions?.length ?? 0} 条渲染指令`);
  };

  const mintSnapshot = async () => {
    const res = await fetch('/api/v1/provenance/snapshot', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ structureId, pmlScript: pmlInput, metrics: { deltaG: '-8.09 kcal/mol', rmsd5DXL: '2.18 A' } }),
    }).then((r) => r.json());
    setSnapshotHash(res.sha256);
    message.success('已生成 DeSci SHA-256 科研存证指纹');
  };

  return (
    <ConfigProvider theme={{ algorithm: theme.darkAlgorithm, zeroRuntime: true }}>
      <Layout style={{ minHeight: '100vh' }}>
        <Header style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <Space>
            <strong style={{ color: '#fff', fontSize: 16 }}>RA3·MolStudio</strong>
            <Tag color="blue">Galacean 1.6 + AntD 6.7 + Go Core</Tag>
          </Space>
          <Space>
            <Button onClick={mintSnapshot}>生成 DeSci 存证</Button>
            <Connector><ConnectButton size="small" /></Connector>
          </Space>
        </Header>
        <Layout>
          <Sider width={320} style={{ padding: 12 }}>
            <QueueAnim type="left" duration={450}>
              <Card key="upload" size="small" title="结构加载（AlphaFold / 本地上传）" style={{ marginBottom: 12 }}>
                <Upload.Dragger action="/api/v1/parse" accept=".pdb,.cif,.mmcif,.pdbqt">
                  拖拽任意 PDB / mmCIF / PDBQT 文件
                </Upload.Dragger>
              </Card>
              <Card key="mode" size="small" title="可视化模式与 PyMOL 终端">
                <Segmented block options={['pLDDT', 'Pocket', 'Superposition']} value={mode} onChange={(v) => setMode(v as any)} />
                <Input.TextArea rows={3} value={pmlInput} onChange={(e) => setPmlInput(e.target.value)} style={{ marginTop: 10 }} />
                <Button type="primary" block onClick={runPyMOL} style={{ marginTop: 8 }}>执行 PyMOL 指令</Button>
                {snapshotHash && <Tag color="green" style={{ marginTop: 8, wordBreak: 'break-all' }}>{snapshotHash}</Tag>}
              </Card>
            </QueueAnim>
          </Sider>
          <Content style={{ padding: 12 }}>
            <canvas ref={canvasRef} style={{ width: '100%', height: 'calc(100vh - 96px)', borderRadius: 12 }} />
          </Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
