import * as z from "zod"

const runInputSchema = z.object({
  module: z.string(),
  cases: z.array(z.object({ schema: z.string(), json: z.unknown() })),
})

const input = runInputSchema.parse(await Bun.file(process.argv[2]).json())
const generated: Record<string, unknown> = await import(input.module)

const results = input.cases.map((testCase) => {
  const schema = generated[testCase.schema]
  if (!(schema instanceof z.ZodType)) {
    throw new Error(`${input.module} exports no schema named ${testCase.schema}`)
  }
  const parsed = schema.safeParse(testCase.json)
  if (!parsed.success) {
    return { accept: false, error: parsed.error.message }
  }
  try {
    return { accept: true, encoded: z.encode(schema, parsed.data) }
  } catch (err) {
    return { accept: true, error: `encode failed: ${err}` }
  }
})

console.log(JSON.stringify(results))
