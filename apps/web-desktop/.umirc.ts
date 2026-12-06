import { defineConfig } from '@umijs/max';

export default defineConfig({
  antd: { dark: true },
  valtio: {},
  request: {},
  codeSplitting: { jsStrategy: 'granularChunks' },
  proxy: {
    '/api': { target: 'http://127.0.0.1:8080', changeOrigin: true },
  },
  routes: [
    { path: '/', redirect: '/studio' },
    { name: '3D 结构工作台', path: '/studio', component: './studio/index' },
  ],
});
