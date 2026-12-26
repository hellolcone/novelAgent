import { fileURLToPath, URL } from 'node:url'

import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'
import UnoCSS from 'unocss/vite'
import { presetWind3 } from 'unocss'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'

export default defineConfig(({ command }) => {
  const isBuild = command === 'build'
  const enableDevTools = process.env.VITE_DEVTOOLS === 'true'

  return {
    plugins: [
      {
        name: 'element-plus-css-mode',
        resolveId(id) {
          if (id === 'virtual:element-plus-css') return '\0virtual:element-plus-css'
        },
        load(id) {
          if (id !== '\0virtual:element-plus-css') return
          return isBuild
            ? [
                "import 'element-plus/es/components/base/style/css'",
                "import 'element-plus/es/components/message/style/css'",
                "import 'element-plus/es/components/message-box/style/css'",
              ].join('\n')
            : "import 'element-plus/dist/index.css'"
        },
      },
      UnoCSS({
        presets: [presetWind3()],
        rules: [
          [
            /^text-\[(\d+(?:\.\d+)?)px\]$/,
            ([, px]) => ({ 'font-size': `${Number(px) / 16}rem` }),
          ],
        ],
        shortcuts: {
          'surface-card':
            'bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] rounded-2xl shadow-[var(--na-card-shadow)]',
          'panel-header':
            'h-13 px-3.5 flex items-center justify-between gap-2 border-0 border-b border-solid border-[var(--na-border)]/70 bg-[var(--na-bg-elevated)] shrink-0',
          'muted-text': 'text-[var(--na-text-muted)]',
        },
      }),
      vue(),
      ...(enableDevTools ? [vueDevTools()] : []),
      AutoImport({
        resolvers: [ElementPlusResolver({ importStyle: isBuild ? 'css' : false })],
        dts: 'src/types/auto-imports.d.ts',
      }),
      Components({
        dirs: [],
        include: [/\.vue$/, /\.vue\?vue/],
        resolvers: [ElementPlusResolver({ importStyle: isBuild ? 'css' : false })],
        dts: 'src/types/components.d.ts',
      }),
    ],
    optimizeDeps: {
      include: [
        'vue',
        'vue-router',
        'pinia',
        '@vueuse/core',
        'axios',
        'element-plus',
        'element-plus/es',
        'element-plus/es/locale/lang/zh-cn',
        '@element-plus/icons-vue',
      ],
    },
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    server: {
      host: '127.0.0.1',
      port: 5173,
      proxy: {
        '/api': {
          target: 'http://127.0.0.1:8888',
          changeOrigin: true,
        },
        '/healthz': {
          target: 'http://127.0.0.1:8888',
          changeOrigin: true,
        },
      },
    },
  }
})
