<script setup>
import { computed, ref, watchEffect } from "vue";
import { formatPublicationTime } from "../../publication/dateTime.js";

const props = defineProps({ snapshots: { type: Array, required: true } });
const canvas = ref(null);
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

watchEffect(() => {
  const element = canvas.value;
  if (!element || !hasPoints.value) return;
  const ctx = element.getContext("2d");
  if (!ctx) return;
  const width = element.width;
  const height = element.height;
  const left = 62;
  const right = width - 28;
  const top = 20;
  const bottom = height - 40;
  const first = points.value[0].time;
  const last = points.value.at(-1).time;
  const max = Math.max(4, ...points.value.flatMap((point) => series.map(({ key }) => point[key] ?? 0)));
  const step = Math.ceil(max / 4);
  const styles = getComputedStyle(element);
  const color = (name, fallback) => styles.getPropertyValue(name).trim() || fallback;
  const x = (time) => first === last ? (left + right) / 2 : left + (time - first) / (last - first) * (right - left);
  const y = (value) => bottom - value / (step * 4) * (bottom - top);

  ctx.clearRect(0, 0, width, height);
  ctx.font = `15px ${styles.fontFamily}`;
  ctx.fillStyle = color("--wt-text-secondary", "#555");
  ctx.strokeStyle = color("--wt-border", "#ddd");
  ctx.textAlign = "right";
  for (let tick = 0; tick <= 4; tick++) {
    const value = tick * step;
    ctx.beginPath();
    ctx.moveTo(left, y(value));
    ctx.lineTo(right, y(value));
    ctx.stroke();
    ctx.fillText(numberFormat.format(value), left - 8, y(value) + 5);
  }
  for (const time of new Set([first, Math.round((first + last) / 2), last])) {
    ctx.textAlign = time === first && first !== last ? "left" : time === last && first !== last ? "right" : "center";
    ctx.fillText(dateFormat.format(time), x(time), height - 14);
  }

  for (const { key, color: seriesColor } of series) {
    ctx.strokeStyle = ctx.fillStyle = color(seriesColor, "#0052d9");
    ctx.lineWidth = 2;
    let previous = null;
    for (const point of points.value) {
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
}, { flush: "post" });
</script>

<template>
  <div v-if="hasPoints" class="work-trend">
    <ul class="work-trend__legend" aria-label="趋势图图例">
      <li v-for="item in series" :key="item.key">
        <span :style="{ backgroundColor: `var(${item.color})` }" aria-hidden="true" />{{ item.label }}
      </li>
    </ul>
    <canvas ref="canvas" width="960" height="260" role="img" aria-label="近 1、6、24 小时播放增量随采集时间的变化" />
    <details>
      <summary>查看趋势数据</summary>
      <table>
        <thead><tr><th scope="col">采集时间（北京时间）</th><th v-for="item in series" :key="item.key" scope="col">{{ item.label }}</th></tr></thead>
        <tbody><tr v-for="point in points" :key="point.time">
          <th scope="row">{{ formatPublicationTime(point.time) }}</th>
          <td v-for="item in series" :key="item.key">{{ point[item.key]?.toLocaleString('zh-CN') ?? '—' }}</td>
        </tr></tbody>
      </table>
    </details>
  </div>
  <p v-else>暂无播放增量数据</p>
</template>

<style scoped>
.work-trend canvas { display: block; width: 100%; max-width: 960px; }
.work-trend__legend { display: flex; flex-wrap: wrap; gap: 16px; padding: 0; list-style: none; }
.work-trend__legend span { display: inline-block; width: 12px; height: 3px; margin: 0 6px 3px 0; }
.work-trend summary { cursor: pointer; }
.work-trend th, .work-trend td { padding: 4px 12px; text-align: left; }
</style>
