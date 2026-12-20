import { copyFile, mkdir } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = dirname(fileURLToPath(import.meta.url))
const source = join(root, '..', 'node_modules', '@mediapipe', 'tasks-vision', 'wasm')
const target = join(root, '..', 'public', 'models', 'wasm')
const files = [
  'vision_wasm_internal.js',
  'vision_wasm_internal.wasm',
  'vision_wasm_module_internal.js',
  'vision_wasm_module_internal.wasm',
]

await mkdir(target, { recursive: true })
for (const file of files) {
  await copyFile(join(source, file), join(target, file))
}
console.log(`pose assets synced: ${files.length} files -> public/models/wasm`)