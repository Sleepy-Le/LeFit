// Decode with browser orientation, then export pixels only. Never fall back to raw bytes.
export async function cleanImage(source: File): Promise<File> {
  if (!['image/jpeg', 'image/png'].includes(source.type) || source.size > 8 * 1024 * 1024)
    throw new Error('仅支持 8 MB 以内的 JPG 或 PNG')
  const bitmap = await createImageBitmap(source, { imageOrientation: 'from-image' })
  try {
    const { width, height } = bitmap
    if (!width || !height || width * height > 25_000_000) throw new Error('照片像素过大')
    const canvas = document.createElement('canvas')
    canvas.width = width
    canvas.height = height
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('无法清理图片')
    ctx.drawImage(bitmap, 0, 0)
    const blob = await new Promise<Blob>((resolve, reject) =>
      canvas.toBlob(b => b ? resolve(b) : reject(new Error('无法清理图片')), source.type, .92))
    if (blob.type !== source.type || blob.size > 8 * 1024 * 1024) throw new Error('请压缩或更换图片')
    return new File([blob], source.type === 'image/png' ? 'photo.png' : 'photo.jpg', { type: source.type })
  } finally {
    bitmap.close()
  }
}
