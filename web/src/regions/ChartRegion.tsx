import { Alert, Paper, Title } from '@mantine/core'
import ReactEChartsCore from 'echarts-for-react/lib/core'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { RegionData } from '../api/types'
import { formatLakh } from '../format/number'
import type { RegionProps } from '../render/registry'
import { useRegionData } from './useRegionData'

echarts.use([BarChart, LineChart, PieChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const num = (v: unknown) => {
  const n = Number(v)
  return Number.isFinite(n) ? n : 0
}
const fmt = (v: unknown) => formatLakh(num(v), 2, 0)

/** Builds the ECharts option. settings: {chart_type: bar|line|pie|area, label_column, value_columns}. */
export function chartOption(settings: Record<string, unknown>, data: RegionData) {
  const type = String(settings.chart_type ?? 'bar')
  const labelCol = String(settings.label_column ?? data.columns[0]?.name ?? '')
  const raw = settings.value_columns
  const valueCols: string[] = Array.isArray(raw) ? raw.map(String)
    : typeof raw === 'string' && raw ? raw.split(',').map((s) => s.trim()).filter(Boolean)
      : data.columns.slice(1, 2).map((c) => c.name)
  const heading = (n: string) => data.columns.find((c) => c.name === n)?.heading ?? n
  const labels = data.rows.map((r) => String(r[labelCol] ?? ''))

  if (type === 'pie') {
    const vc = valueCols[0]
    return {
      tooltip: { trigger: 'item', valueFormatter: fmt },
      legend: { type: 'scroll' },
      series: [{ type: 'pie', radius: '65%', name: heading(vc), data: data.rows.map((r) => ({ name: String(r[labelCol] ?? ''), value: num(r[vc]) })) }],
    }
  }
  return {
    tooltip: { trigger: 'axis', valueFormatter: fmt },
    legend: valueCols.length > 1 ? { type: 'scroll' } : undefined,
    grid: { containLabel: true, left: 8, right: 16, top: 32, bottom: 8 },
    xAxis: { type: 'category', data: labels },
    yAxis: { type: 'value', axisLabel: { formatter: (v: number) => fmt(v) } },
    series: valueCols.map((vc) => ({
      type: type === 'bar' ? 'bar' : 'line',
      name: heading(vc),
      ...(type === 'area' ? { areaStyle: {} } : {}),
      data: data.rows.map((r) => num(r[vc])),
    })),
  }
}

export function ChartRegion({ region, children, top }: RegionProps) {
  const { data, error } = useRegionData(region, { limit: 1000 })
  return (
    <Paper withBorder p="md">
      {region.title && <Title order={4} mb="xs">{region.title}</Title>}
      {top}
      {error && <Alert color="red">{error.message}</Alert>}
      {data && <ReactEChartsCore echarts={echarts} option={chartOption(region.settings, data)} style={{ height: 320 }} notMerge />}
      {children}
    </Paper>
  )
}
