import { Fragment, Slice } from '@tiptap/pm/model'

export function parsePlainTextToSlice(text, schema, marks = []) {
  if (!text) return null

  const normalizedText = text.replace(/\r\n?/g, '\n')
  if (!normalizedText.includes('\n')) return null

  const paragraphs = normalizedText.split('\n').map((line) =>
    line
      ? schema.nodes.paragraph.create(null, schema.text(line, marks))
      : schema.nodes.paragraph.create()
  )

  return new Slice(Fragment.fromArray(paragraphs), 0, 0)
}
