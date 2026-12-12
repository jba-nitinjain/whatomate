import { describe, it, expect } from 'vitest'
import { replaceVariablesWithSamples } from './templatePreview'

describe('replaceVariablesWithSamples', () => {
  it('fills positional variables by index', () => {
    const out = replaceVariablesWithSamples('Hi {{1}}, order {{2}}', 'body', [
      { component: 'body', index: 1, value: 'Asha' },
      { component: 'body', index: 2, value: '#42' },
    ])
    expect(out).toBe('Hi Asha, order #42')
  })

  it('fills named variables by their position in our editor', () => {
    const out = replaceVariablesWithSamples('Hi {{customer_name}}, code {{code}}', 'body', [
      { component: 'body', index: 1, value: 'Asha' },
      { component: 'body', index: 2, value: 'X9' },
    ])
    expect(out).toBe('Hi Asha, code X9')
  })

  it('prefers param_name and repeats a name with one value', () => {
    const out = replaceVariablesWithSamples('{{name}} and {{name}}', 'body', [
      { component: 'body', param_name: 'name', value: 'Ravi' },
    ])
    expect(out).toBe('Ravi and Ravi')
  })

  it('ignores other components and shows missing samples as [name]', () => {
    const out = replaceVariablesWithSamples('{{1}} {{city}}', 'header', [
      { component: 'body', index: 1, value: 'nope' },
    ])
    expect(out).toBe('[1] [city]')
  })
})
