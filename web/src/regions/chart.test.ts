import { expect, it, vi } from 'vitest'

vi.mock('echarts-for-react/lib/core', () => ({ default: () => null }))
const { chartOption } = await import('./ChartRegion')

const data = {
  columns: [{ name: 'm', heading: 'Month', escape: true }, { name: 'a', heading: 'A', escape: true }, { name: 'b', heading: 'B', escape: true }],
  rows: [{ m: 'Jan', a: 1234567, b: '2' }, { m: 'Feb', a: 5, b: null }], total: 2,
}

it('one series per value column with lakh-formatted tooltips', () => {
  const o = chartOption({ chart_type: 'bar', label_column: 'm', value_columns: ['a', 'b'] }, data) as any
  expect(o.series.map((s: any) => [s.type, s.name, s.data])).toEqual([['bar', 'A', [1234567, 5]], ['bar', 'B', [2, 0]]])
  expect(o.xAxis.data).toEqual(['Jan', 'Feb'])
  expect(o.tooltip.valueFormatter(1234567)).toBe('12,34,567')
})

it('pie and area', () => {
  const p = chartOption({ chart_type: 'pie', label_column: 'm', value_columns: ['a'] }, data) as any
  expect(p.series[0].data[0]).toEqual({ name: 'Jan', value: 1234567 })
  const a = chartOption({ chart_type: 'area', label_column: 'm', value_columns: ['a'] }, data) as any
  expect(a.series[0].areaStyle).toBeDefined()
})
