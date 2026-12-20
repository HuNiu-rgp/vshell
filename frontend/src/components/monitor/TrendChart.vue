<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import * as echarts from 'echarts'
const props = defineProps<{
  points: { ts: number; cpu: number; memory: number; rx: number; tx: number }[]
  metric: 'cpu' | 'memory' | 'network'
  labels: string[]
}>()
const el = ref<HTMLElement>()
let chart: echarts.ECharts | undefined
const observer = new ResizeObserver(() => chart?.resize())
function draw() {
  if (!chart || !el.value) return
  const color = getComputedStyle(el.value).color
  const net = props.metric === 'network'
  const fields = net ? (['rx', 'tx'] as const) : [props.metric as 'cpu' | 'memory']
  const unit = net ? ' KB/s' : '%'
  const times = props.points.map((p) => p.ts)
  chart.setOption(
    {
      animation: false,
      grid: { top: 15, bottom: 29, left: 5, right: 12, containLabel: true },
      tooltip: {
        trigger: 'axis',
        renderMode: 'richText',
        valueFormatter: (v: number) => v.toFixed(1) + unit,
      },
      xAxis: {
        type: 'time',
        min: 'dataMin',
        max: 'dataMax',
        splitNumber: 3,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color, fontSize: 11, hideOverlap: true, formatter: '{HH}:{mm}:{ss}' },
      },
      yAxis: {
        type: 'value',
        min: 0,
        max: net ? undefined : 100,
        interval: net ? undefined : 25,
        splitNumber: 4,
        axisLabel: { color, fontSize: 11, formatter: '{value}' + unit },
        splitLine: { lineStyle: { type: 'dotted', color, opacity: 0.25 } },
      },
      series: fields.map((field, i) => ({
        type: 'line',
        name: props.labels[i],
        color: i ? '#eda746' : '#84b8ef',
        symbolSize: 4,
        showSymbol: times.length < 2,
        lineStyle: { width: 1.8, type: i ? 'dashed' : 'solid' },
        areaStyle: props.metric === 'memory' ? { opacity: 0.12 } : undefined,
        data: props.points.flatMap((p, j) =>
          j && p.ts - times[j - 1] > 7500
            ? [
                [p.ts - 1, null],
                [p.ts, p[field]],
              ]
            : [[p.ts, p[field]]],
        ),
      })),
    },
    true,
  )
}
onMounted(() => {
  chart = echarts.init(el.value!)
  observer.observe(el.value!)
  draw()
})
watch(() => [props.points, props.metric, props.labels], draw, { flush: 'post' })
onBeforeUnmount(() => {
  observer.disconnect()
  chart?.dispose()
})
</script>
<template><div ref="el" class="plot" /></template>
<style scoped>
.plot {
  height: 210px;
  min-width: 0;
  color: var(--muted);
}
</style>
