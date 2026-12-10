<script setup>
import { computed, ref, useId, watchEffect } from "vue";
import { formatPublicationTime } from "../../publication/dateTime.js";

const props = defineProps({ snapshots: { type: Array, required: true } });
const canvas = ref(null);
const showData = ref(false);
const dataId = useId();
const series = [
  { key: "delta_view_1h", label: "1 小时", color: "--wt-primary" },
  { key: "delta_view_6h", label: "6 小时", color: "--wt-color-success" },
  { key: "delta_view_24h", label: "24 小时", color: "--wt-color-warning" },
];
const points = computed(() => props.snapshots
  .map((snapshot) => ({ ...snapshot, time: Date.parse(snapshot.collected_at) }))
  .filter(({ time }) => Number.isFinite(time))
  .sort((a, b) => a.time - b.time));
const hasPoints = computed(() => points.value.some((point) =>
  series.some(({ key }) => Number.isFinite(point[key]))));
const dateFormat = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false,
});
const numberFormat = new Intl.NumberFormat("zh-CN", { notation: "compact" });

function draw(element, data) {
  const ctx = element.getContext("2d");
  const { width, height } = element.getBoundingClientRect();
  if (!ctx || width < 100 || height === 0) return;
  const scale = window.devicePixelRatio || 1;
  element.width = Math.round(width * scale);
  element.height = Math.round(height * scale);
  ctx.setTransform(scale, 0, 0, scale, 0, 0);

  const left = 52;
  const right = width - 16;
  const top = 20;
  const bottom = height - 32;
  const first = data[0].time;
  const last = data.at(-1).time;
  const max = Math.max(4, ...data.flatMap((point) => series.map(({ key }) => point[key] ?? 0)));
  const step = Math.ceil(max / 4);
  const styles = getComputedStyle(element);
  const token = (name) => styles.getPropertyValue(name).trim();
  const color = (name) => token(name) || styles.color;
  const x = (time) => first === last ? (left + right) / 2 : left + (time - first) / (last - first) * (right - left);
  const y = (value) => bottom - value / (step * 4) * (bottom - top);

  ctx.clearRect(0, 0, width, height);
  ctx.font = `${token("--wt-font-size-assist") || styles.fontSize} ${styles.fontFamily}`;
  ctx.fillStyle = color("--wt-text-secondary");
  ctx.strokeStyle = color("--wt-border");
  ctx.textAlign = "right";
  for (let tick = 0; tick <= 4; tick++) {
    const value = tick * step;
    ctx.beginPath();
    ctx.moveTo(left, y(value));
    ctx.lineTo(right, y(value));
    ctx.stroke();
    ctx.fillText(numberFormat.format(value), left - 8, y(value) + 5);
  }
  const timeTicks = width >= 400 ? [first, Math.round((first + last) / 2), last] : [first, last];
  for (const time of new Set(timeTicks)) {
    ctx.textAlign = time === first && first !== last ? "left" : time === last && first !== last ? "right" : "center";
    ctx.fillText(dateFormat.format(time), x(time), height - 14);
  }

  for (const { key, color: seriesColor } of series) {
    ctx.strokeStyle = ctx.fillStyle = color(seriesColor);
    ctx.lineWidth = 2;
    let previous = null;
    for (const point of data) {
      if (!Number.isFinite(point[key])) {
        previous = null;
        continue;
      }
      const current = [x(point.time), y(point[key])];
      if (previous) {
        ctx.beginPath();
        ctx.moveTo(...previous);
        ctx.lineTo(...current);
        ctx.stroke();
      }
      ctx.beginPath();
      ctx.arc(...current, 2.5, 0, 2 * Math.PI);
      ctx.fill();
      previous = current;
    }
  }
}

watchEffect((onCleanup) => {
  const element = canvas.value;
  const data = points.value;
  if (!element || !hasPoints.value) return;
  draw(element, data);
  const observer = new ResizeObserver(() => draw(element, data));
  observer.observe(element);
  onCleanup(() => observer.disconnect());
}, { flush: "post" });
</script>

<template>
  <div v-if="hasPoints" class="work-trend">
    <ul class="work-trend__legend" aria-label="趋势图图例">
      <li v-for="item in series" :key="item.key">
        <span :style="{ backgroundColor: `var(${item.color})` }" aria-hidden="true" />{{ item.label }}
      </li>
    </ul>
    <canvas ref="canvas" role="img" aria-label="近 1、6、24 小时播放增量随采集时间的变化" />
    <t-button theme="primary" variant="text" :aria-expanded="showData" :aria-controls="dataId" @click="showData = !showData">
      {{ showData ? "收起趋势数据" : "查看趋势数据" }}
    </t-button>
    <div v-show="showData" :id="dataId" class="resource-data-table work-trend__data">
        <table>
          <thead><tr><th scope="col">采集时间（北京时间）</th><th v-for="item in series" :key="item.key" scope="col">{{ item.label }}</th></tr></thead>
          <tbody><tr v-for="point in points" :key="point.time">
            <th scope="row">{{ formatPublicationTime(point.time) }}</th>
            <td v-for="item in series" :key="item.key">{{ point[item.key]?.toLocaleString('zh-CN') ?? '—' }}</td>
          </tr></tbody>
        </table>
    </div>
  </div>
  <p v-else>暂无播放增量数据</p>
</template>

<style scoped>
.work-trend { min-width: 0; }
.work-trend canvas { display: block; width: 100%; height: 260px; max-width: 960px; }
.work-trend__data { overflow-x: auto; }
.work-trend__legend { display: flex; flex-wrap: wrap; gap: 16px; padding: 0; list-style: none; }
.work-trend__legend span { display: inline-block; width: 12px; height: 3px; margin: 0 6px 3px 0; }
.work-trend th, .work-trend td { padding: 4px 12px; text-align: left; }
</style>
