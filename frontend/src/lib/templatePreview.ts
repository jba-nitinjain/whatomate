/**
 * A sample value as the template editor stores it in `sample_values`. Our
 * editor keys every variable by `index`, its position of appearance (1-based)
 * within the component; samples saved elsewhere may carry `param_name` for a
 * named variable instead.
 */
export interface TemplateSampleValue {
  component: string
  index?: number
  param_name?: string
  value: string
}

const isPositional = (name: string) => /^\d+$/.test(name)

/**
 * Replace {{1}} / {{name}} placeholders with their sample values for the
 * template preview. {{n}} uses the sample with `index: n`. {{name}} uses the
 * sample with `param_name: name`, or else the sample at the position where
 * that name first appears, so every occurrence of a repeated name shows the
 * same value. A variable without a sample value is shown as `[name]`.
 */
export function replaceVariablesWithSamples(
  text: string,
  component: string,
  samples?: TemplateSampleValue[] | null,
): string {
  if (!text) return text
  const inComponent = (samples ?? []).filter(s => s.component === component && s.value)
  const firstPosition = new Map<string, number>()
  let position = 0
  return text.replace(/\{\{([^}]+)\}\}/g, (_match, varName: string) => {
    position++
    const trimmed = varName.trim()
    if (isPositional(trimmed)) {
      const n = parseInt(trimmed)
      const sv = inComponent.find(s => !s.param_name && s.index === n)
      return sv?.value || `[${trimmed}]`
    }
    if (!firstPosition.has(trimmed)) firstPosition.set(trimmed, position)
    const at = firstPosition.get(trimmed)
    const sv = inComponent.find(s => s.param_name === trimmed)
      ?? inComponent.find(s => !s.param_name && s.index === at)
    return sv?.value || `[${trimmed}]`
  })
}
