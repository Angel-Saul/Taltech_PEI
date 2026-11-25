// Compilación de verificación: Vue SFC (@vue/compiler-sfc del proyecto) + esbuild Linux.
// Uso: node build.mjs <dirFrontend> <outDir>
import { createRequire } from 'node:module'
import fs from 'node:fs'
import path from 'node:path'

const [root, out] = process.argv.slice(2)
const require = createRequire(path.join(root, 'node_modules/'))
const sfc = require('@vue/compiler-sfc')
const esbuild = createRequire('/opt/npm-tools/node_modules/')('esbuild')

const vuePlugin = {
  name: 'vue',
  setup(build) {
    build.onLoad({ filter: /\.vue$/ }, async (args) => {
      const source = fs.readFileSync(args.path, 'utf8')
      const { descriptor, errors } = sfc.parse(source, { filename: args.path })
      if (errors.length) return { errors: errors.map(e => ({ text: String(e.message || e) })) }
      const id = Buffer.from(args.path).toString('hex').slice(-8)
      const script = sfc.compileScript(descriptor, { id, inlineTemplate: true, sourceMap: false })
      let code = script.content
      const css = descriptor.styles.map(s => sfc.compileStyle({ source: s.content, id: `data-v-${id}`, scoped: s.scoped, filename: args.path })).map(r => { if (r.errors.length) throw r.errors[0]; return r.code }).join('\n')
      if (descriptor.styles.some(s => s.scoped)) code = code.replace(/export default\s*\/\*#__PURE__\*\/_defineComponent\(|export default\s*/, m => m) + `\n`
      if (css) code += `\nconst __s=document.createElement('style');__s.textContent=${JSON.stringify(css)};document.head.appendChild(__s);`
      if (descriptor.styles.some(s => s.scoped)) code = code.replace(/export default (\/\*#__PURE__\*\/)?_defineComponent\(\{/, m => m + `__scopeId:'data-v-${id}',`)
      return { contents: code, loader: 'js', resolveDir: path.dirname(args.path) }
    })
  },
}

const env = { 'import.meta.env.VITE_API_URL': JSON.stringify(process.env.VITE_API_URL || 'http://localhost:8080'), 'import.meta.env.DEV': 'false', 'import.meta.env.PROD': 'true', __VUE_OPTIONS_API__: 'true', __VUE_PROD_DEVTOOLS__: 'false', __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: 'false', 'process.env.NODE_ENV': '"production"' }
const result = await esbuild.build({
  entryPoints: [path.join(root, 'src/main.js')], bundle: true, minify: true, format: 'esm', outdir: path.join(out, 'assets'),
  plugins: [vuePlugin], define: env, nodePaths: [path.join(root, 'node_modules')], metafile: true, logLevel: 'warning',
  loader: { '.svg': 'file', '.png': 'file', '.webp': 'file' }, alias: { vue: path.join(root, 'node_modules/vue/dist/vue.runtime.esm-bundler.js') },
})
let html = fs.readFileSync(path.join(root, 'index.html'), 'utf8').replace(/<script type="module" src="\/src\/main.js"><\/script>/, '<link rel="stylesheet" href="/assets/main.css"><script type="module" src="/assets/main.js"></script>')
fs.writeFileSync(path.join(out, 'index.html'), html)
if (fs.existsSync(path.join(root, 'public'))) fs.cpSync(path.join(root, 'public'), out, { recursive: true })
for (const [f, o] of Object.entries(result.metafile.outputs)) console.log(path.basename(f), (o.bytes / 1024).toFixed(1) + ' KiB')
