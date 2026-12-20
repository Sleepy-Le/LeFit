<script setup lang="ts">
import { ArrowRight } from '@element-plus/icons-vue'
defineProps<{
  label: string
  title?: string
  photoCount?: number
  entry?: {
    time: string
    lines: string[]
    workout: string
    minutes: number
    moves: number
    kcal: number
    goal: number
  }
}>()
const format = (n: number) => n.toLocaleString('en-US')
</script>
<template>
  <div :class="entry ? 'sample' : 'personal'">
    <section class="paper" :aria-label="label">
      <div class="copy" aria-live="polite">
        <h2>
          {{ title ?? '今日手帐' }}
          <svg viewBox="0 0 58 42" aria-hidden="true">
            <path d="M27 38Q16 29 3 35L8 5Q21 0 32 7Q42 0 56 5L51 35Q37 29 27 38ZM27 38L32 7" />
          </svg>
        </h2>
        <time v-if="entry"><svg viewBox="0 0 44 26" aria-hidden="true">
          <path d="M1 24H43M11 24a11 11 0 0 1 22 0M22 2v6M7 8l5 4M37 8l-5 4" /></svg>{{ entry.time }}</time>
        <p v-for="line in entry?.lines" :key="line">{{ line }}</p>
        <slot name="excerpt" />
      </div>
      <div class="collage" :class="{ blank: photoCount === 0, single: photoCount === 1 }">
        <svg v-if="photoCount === 0" class="notebook" viewBox="0 0 400 245" aria-hidden="true">
          <rect x="17" y="24" width="370" height="210" rx="10" fill="#789067" />
          <path
            d="M24 15Q108 -7 202 22Q290 -7 380 15V222Q286 200 202 230Q108 200 24 222Z"
            fill="#fffdf5"
            stroke="#cbbb9b"
          />
          <path d="M202 22V230" stroke="#decfae" stroke-width="3" />
          <g stroke="#d8ccb5" fill="none">
            <path
              v-for="i in 8"
              :key="i"
              :transform="'translate(0,' + i * 20 + ')'"
              d="M44 20Q110 8 184 25M220 25Q295 8 360 20"
            />
          </g>
          <path d="M324 8V72L339 62L354 72V10" fill="#94a77a" />
        </svg>
        <div v-else class="print landscape">
          <div><slot name="main-photo" /></div>
        </div>
        <div v-if="entry || photoCount === 2" class="print breakfast">
          <div><slot name="small-photo" /></div>
        </div>
        <svg class="sprig" viewBox="0 0 120 175" aria-hidden="true">
          <defs>
            <linearGradient id="leaf">
              <stop stop-color="#798250" />
              <stop offset=".5" stop-color="#c4c39a" />
              <stop offset="1" stop-color="#878958" />
            </linearGradient>
          </defs>
          <path
            d="M109 172Q52 106 29 28M73 126L34 95M80 135L87 107M60 99L62 63M45 72L22 53"
            fill="none"
            stroke="#856837"
            stroke-width="2"
          />
          <g fill="url(#leaf)">
            <ellipse
              v-for="([x, y, r], i) in [
                [25, 24, -15],
                [21, 56, -55],
                [65, 68, 26],
                [26, 92, -60],
                [91, 101, 32],
                [55, 127, 70],
              ]"
              :key="i"
              :cx="x"
              :cy="y"
              rx="15"
              ry="22"
              :transform="'rotate(' + r + ' ' + x + ' ' + y + ')'"
            />
          </g>
        </svg>
        <svg class="ink" viewBox="0 0 120 24" aria-hidden="true">
          <path d="M1 23Q73 -11 59 9T119 1" />
        </svg>
      </div>
      <slot name="actions" />
    </section>
    <div class="summaries">
      <slot name="summaries" />
      <template v-if="entry">
        <router-link to="/workout">
          <div class="training" aria-hidden="true"><slot name="training" /></div>
          <div>
            <b>今日训练</b><strong>{{ entry.workout }}</strong>{{ entry.minutes }} 分钟 ・ {{ entry.moves }} 个动作
          </div>
          <el-icon><ArrowRight /></el-icon>
        </router-link>
        <router-link to="/checkin?section=food" class="food">
          <b>今日饮食</b>
          <svg viewBox="0 0 40 40" aria-hidden="true">
            <circle cx="20" cy="20" r="17" stroke="#ebe8e4" />
            <circle
              cx="20"
              cy="20"
              r="17"
              pathLength="100"
              :stroke-dasharray="(entry.kcal / entry.goal) * 100 + ' 100'"
              stroke="#80a86b"
            />
          </svg>
          <div>
            <strong>{{ format(entry.kcal) }}</strong> / {{ format(entry.goal) }} kcal
          </div>
          <el-icon><ArrowRight /></el-icon>
        </router-link>
      </template>
    </div>
  </div>
</template>
<style scoped>
.sample,
.personal {
  --serif: 'Songti SC', SimSun, serif;
  --gap: clamp(10px, 1.3vw, 20px);
  --accent: #315e27;
}
.paper {
  display: grid;
  grid-template-columns: 45% 55%;
  align-items: center;
  border: 1px solid #eadccb;
  border-radius: clamp(18px, 2.1vw, 32px);
  padding: 3.8% 3% 3.8% 5%;
  background: radial-gradient(ellipse at 30% 50%, #fffcf6ad, transparent 68%),
    repeating-linear-gradient(150deg, #b9936807 0 1px, transparent 1px 4px),
    linear-gradient(125deg, #f7efe3, #fff8ef 42%, #f0e3d4);
  box-shadow: inset 0 1px 2px #fff;
}
.personal .copy {
  min-width: 0;
}
.personal .copy h2 {
  margin-bottom: 0.35em;
}
.personal .print > div {
  position: relative;
}
.personal .print :deep(.file-image) {
  position: absolute;
  inset: 0;
  background: #ece6d8;
}
.personal .print :deep(.file-image__placeholder) {
  color: #665638;
}
.landscape::before {
  z-index: 1;
  pointer-events: none;
}
.collage > svg {
  pointer-events: none;
}
.single .landscape {
  grid-column: 2/5;
  width: 81%;
  justify-self: center;
}
.notebook {
  width: 85%;
  grid-column: 2/5;
  grid-row: 1;
  justify-self: center;
  transform: rotate(-5deg);
  filter: drop-shadow(0 6px 8px #99785226);
}
.blank .ink {
  display: none;
}
.copy {
  font: clamp(1.1rem, 2.37vw, 2.15rem) / 1.8 var(--serif);
  letter-spacing: 0.07em;
}
.copy svg,
.ink {
  width: 1em;
  fill: none;
  stroke: #587337;
  stroke-width: 2;
}
h2,
time {
  display: flex;
  align-items: center;
  gap: 0.4em;
}
h2 {
  -webkit-text-stroke: 0.02em;
  font-size: 2.08em;
  line-height: 1.23;
  margin: 0 0 0.2em;
  letter-spacing: 0.03em;
  gap: 0.25em;
}
time {
  color: #436722;
  font:
    500 0.88em/1.6 Arial,
    sans-serif;
  letter-spacing: 0.02em;
}
time svg {
  width: 1.6em;
}
p {
  border-bottom: 1px solid #a78b6433;
  width: 92%;
  margin: 0;
  color: #201f19;
}
.collage {
  grid-column: 2;
  grid-row: 1/3;
  display: grid;
  grid-template-columns: 6% 53% 20% 16%;
  align-items: center;
  isolation: isolate;
}
.print {
  grid-row: 1;
  background: #fff9f1;
  padding: 2%;
  box-shadow: 0 5px 13px #64390e45;
  position: relative;
}
.print div,
.training {
  aspect-ratio: 1.42;
}
.landscape {
  grid-column: 2/4;
  transform: rotate(-4deg) translateY(-3%);
}

.landscape:before {
  content: '';
  position: absolute;
  top: -4%;
  left: 39%;
  width: 24%;
  height: 10%;
  transform: rotate(-5deg);
  background: #a7aa7ca6;
  clip-path: polygon(1% 0, 100% 0, 99% 23%, 100% 44%, 99% 65%, 100% 100%, 0 100%, 1% 70%, 0 40%);
}
.breakfast {
  grid-column: 3/5;
  align-self: end;
  padding: 4% 4% 9%;
  transform: rotate(7deg) translate(5%, 11%);
}
.breakfast div {
  aspect-ratio: 1.24;
}
.sprig {
  grid-row: 1;
  grid-column: 1/3;
  width: 36%;
  align-self: end;
  transform: translate(-8%, 18%);
  filter: drop-shadow(3px 5px 4px #70492452);
}
.ink {
  grid-row: 1;
  grid-column: 2/3;
  width: 36%;
  justify-self: end;
  align-self: end;
  transform: translateY(100%);
  stroke-width: 1.2;
}
.summaries {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  gap: var(--gap);
  margin-top: var(--gap);
  font-size: clamp(1rem, 1.72vw, 1.55rem);
  color: #101f18;
}
.summaries > a,
.summaries > :slotted(.brief) {
  background: #fffdfc;
  border-radius: var(--lf-radius);
  border: 1px solid #e7e3df;
  display: flex;
  align-items: center;
  gap: 5%;
  padding: 2% 4%;
  line-height: 1.5;
  box-shadow: 0 3px 12px #4c451507;
}
.training {
  width: 30%;

  aspect-ratio: 1.32;
  border-radius: 0.6em;
}
.summaries > a:not(.food) strong {
  display: block;
  font-size: 1.4em;
}
.summaries > a .el-icon {
  font-size: 1em;
  border: 2px solid currentColor;
  border-radius: 50%;
  margin-left: auto;
  width: 2em;
  height: 2em;
  color: var(--accent);
  flex-shrink: 0;
}
.food b {
  align-self: flex-start;
}
.food strong {
  display: inline;
  font-size: 1.5em;
}
.food > svg {
  width: 19%;
  transform: rotate(-90deg);
  fill: none;
  stroke-width: 4;
  stroke-linecap: round;
  margin-left: -6%;
  margin-top: 5%;
}
.sample a:hover {
  filter: brightness(0.95);
}
@media (max-width: 800px) {
  .sample,
  .personal {
    max-width: 540px;
    margin: auto;
    --gap: 7px;
  }
  .blank {
    display: none;
  }
  .personal .paper {
    padding-block: 4% 3%;
  }
  .paper {
    display: flex;
    flex-direction: column;
    padding: 3% 4% 1%;
  }
  .copy {
    font-size: clamp(1rem, 5.05vw, 1.5rem);
    width: 93%;
    letter-spacing: 0.04em;
  }
  .copy p {
    width: 100%;
  }
  .copy h2 {
    font-size: min(1.78em, 13vw);
    margin-bottom: 0.12em;
  }
  .collage {
    width: 100%;
    grid-template-columns: 9% 51% 16% 20%;
    margin: 6% 0 8%;
  }
  .landscape div {
    aspect-ratio: 1.8;
  }
  .sprig {
    width: 27%;
    transform: translate(0, 31%);
  }
  .ink {
    width: 32%;
  }
  .summaries {
    grid-template-columns: 1fr;
    font-size: clamp(0.9rem, 3.9vw, 1.05rem);
  }
  .summaries > a,
  .summaries > :slotted(.brief) {
    padding: 2% 3%;
    border-radius: 15px;
    gap: 5%;
  }
  .summaries strong {
    font-size: 1.3em;
  }
  .summaries .food {
    display: grid;
    grid-template-columns: 18% 1fr auto;
    row-gap: 0;
  }
  .food b {
    grid-column: 2;
  }
  .food > svg {
    grid-column: 1;
    grid-row: 1/3;
    width: 100%;
    margin: 0;
  }
  .food strong {
    font-size: 1.52em;
  }
  .food .el-icon {
    grid-column: 3;
    grid-row: 1/3;
  }
}
</style>
