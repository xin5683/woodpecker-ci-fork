import { readdirSync, readFileSync } from 'node:fs';
import { availableParallelism } from 'node:os';
import path from 'node:path';
import process from 'node:process';
import VueI18nPlugin from '@intlify/unplugin-vue-i18n/vite';
import vue from '@vitejs/plugin-vue';
import type { Plugin } from 'vite';
import svgLoader from 'vite-svg-loader';
import { defineConfig } from 'vitest/config';
import tailwindcss from '@tailwindcss/vite';

const TEST_FILE_RE = /\.(?:spec|test)\.ts$/;
const MOCK_CALL_RE = /\bvi\.(?:mock|doMock|stubGlobal)\(|enableAutoUnmount\(/;
const DOM_USAGE_RE =
  /@vue\/test-utils|\bmount\b|\bshallowMount\b|\bdocument\b|\bwindow\b|\blocalStorage\b|\bsessionStorage\b|\bHTMLElement\b|\bCustomEvent\b|\bEventSource\b|\bResizeObserver\b|\bIntersectionObserver\b|\bmatchMedia\b|\bnavigator\b|\blocation\b|\bcreateApp\b|@vitest-environment|from 'pinia'|~\/store\/|~\/compositions\/|\.\.\/useDate/;

// Partition test files so pure-logic and mock-free DOM specs reuse workers
// (avoiding per-file happy-dom + module-graph startup) while specs using
// module mocks stay strictly isolated.
function classifyTestFiles(rootDir: string) {
  const unit: string[] = [];
  const domShared: string[] = [];
  const domIsolated: string[] = [];

  const walk = (dir: string) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        walk(full);
        continue;
      }
      if (!TEST_FILE_RE.test(entry.name)) continue;
      const rel = path.relative(rootDir, full).replaceAll('\\', '/');
      const source = readFileSync(full, 'utf8');
      if (MOCK_CALL_RE.test(source)) {
        domIsolated.push(rel);
      } else if (DOM_USAGE_RE.test(source)) {
        domShared.push(rel);
      } else {
        unit.push(rel);
      }
    }
  };

  walk(path.join(rootDir, 'src'));
  return { unit, domShared, domIsolated };
}

function woodpeckerInfoPlugin(): Plugin {
  return {
    name: 'woodpecker-info',
    configureServer() {
      const info = 'Access the Crow UI at http://localhost:8000/\n\n';
      console.log(info);
    },
  };
}

function externalCSSPlugin(): Plugin {
  return {
    name: 'external-css',
    transformIndexHtml: {
      order: 'post',
      handler() {
        return [
          {
            tag: 'link',
            attrs: { rel: 'stylesheet', type: 'text/css', href: '/assets/custom.css' },
            injectTo: 'head',
          },
        ];
      },
    },
  };
}

// https://vitejs.dev/config/
export default defineConfig(({ mode }) => {
  const isTest = mode === 'test';
  return {
    plugins: [
      !isTest && tailwindcss(),
      vue(),
      VueI18nPlugin({
        include: path.resolve(import.meta.dirname, 'src/assets/locales/**'),
      }),
      (() => {
        const virtualModuleId = 'virtual:vue-i18n-supported-locales';
        const resolvedVirtualModuleId = `\0${virtualModuleId}`;

        const filenames = readdirSync('src/assets/locales/').map((filename) => filename.replace('.json', ''));

        return {
          name: 'vue-i18n-supported-locales',

          resolveId(id) {
            if (id === virtualModuleId) {
              return resolvedVirtualModuleId;
            }
          },

          load(id) {
            if (id === resolvedVirtualModuleId) {
              return `export const SUPPORTED_LOCALES = ${JSON.stringify(filenames)}`;
            }
          },
        };
      })(),
      svgLoader(),
      !isTest && externalCSSPlugin(),
      !isTest && woodpeckerInfoPlugin(),
    ],
    resolve: {
      alias: {
        '~/': `${path.resolve(import.meta.dirname, 'src')}/`,
      },
    },
    logLevel: 'warn',
    build: {
      chunkSizeWarningLimit: 1000,
      rollupOptions: {
        output: {
          manualChunks(id) {
            if (
              id.includes('node_modules/vue/') ||
              id.includes('node_modules/vue-router/') ||
              id.includes('node_modules/pinia/')
            ) {
              return 'vue';
            }
            if (id.includes('node_modules/vue-i18n/')) {
              return 'vue-i18n';
            }
            if (id.includes('node_modules/@vueuse/core/')) {
              return 'vueuse';
            }
            if (id.includes('node_modules/@iconify/vue/') || id.includes('node_modules/simple-icons/')) {
              return 'icons';
            }
          },
        },
      },
    },
    server: {
      allowedHosts: true,
      host: process.env.VITE_DEV_SERVER_HOST ?? '127.0.0.1',
      port: 8010,
    },
    test: (() => {
      const { unit, domShared, domIsolated } = isTest
        ? classifyTestFiles(import.meta.dirname)
        : { unit: [], domShared: [], domIsolated: [] };
      return {
        globals: true,
        // The default 5s is too tight on a CI agent that also builds the images
        // and runs the Go tests, where tests that take a second alone time out.
        testTimeout: 30_000,
        hookTimeout: 30_000,
        pool: 'threads',
        // Cap worker count so large shared CI hosts do not thrash CPU/RAM across
        // concurrent pipeline steps.
        maxWorkers: Math.min(availableParallelism(), 8),
        projects: [
          {
            extends: true,
            test: {
              name: 'unit',
              environment: 'node',
              isolate: false,
              include: unit,
            },
          },
          {
            extends: true,
            test: {
              name: 'dom',
              environment: 'happy-dom',
              isolate: false,
              setupFiles: ['./test-setup.ts'],
              include: domShared,
            },
          },
          {
            extends: true,
            test: {
              name: 'isolated',
              environment: 'happy-dom',
              isolate: true,
              setupFiles: ['./test-setup.ts'],
              include: domIsolated,
            },
          },
        ],
      };
    })(),
  };
});
