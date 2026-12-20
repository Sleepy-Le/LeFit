<script setup lang="ts">
import { computed } from 'vue'

import NutritionResultCard from './NutritionResultCard.vue'
import ExerciseGuideCard from './ExerciseGuideCard.vue'
import RiskCheckCard from './RiskCheckCard.vue'
import TrainingPlanCard from './TrainingPlanCard.vue'

import type { NutritionStructured } from '@/types/checkin'
import type {
  ExerciseGuideStructured,
  RiskCheckStructured,
  StructuredAgentResult,
  TrainingPlanStructured,
} from '@/types/trainingPlan'

const props = defineProps<{
  messageId?: string
  intent: string
  structured: StructuredAgentResult
  planId?: number | null
  adopted?: boolean
  adopting?: boolean
}>()

defineEmits<{ adopt: [planId: number] }>()

const plan = computed<TrainingPlanStructured | null>(() =>
  props.intent === 'training_plan'
    ? (props.structured as TrainingPlanStructured)
    : null,
)
const guide = computed<ExerciseGuideStructured | null>(() =>
  props.intent === 'exercise_guide'
    ? (props.structured as ExerciseGuideStructured)
    : null,
)
const risk = computed<RiskCheckStructured | null>(() =>
  props.intent === 'risk_check' ? (props.structured as RiskCheckStructured) : null,
)
const nutrition = computed<NutritionStructured | null>(() =>
  props.intent === 'nutrition' ? (props.structured as NutritionStructured) : null,
)
</script>

<template>
  <TrainingPlanCard
    v-if="plan"
    :plan="plan"
    :plan-id="planId"
    :adopted="adopted"
    :adopting="adopting"
    @adopt="$emit('adopt', $event)"
  />
  <ExerciseGuideCard v-else-if="guide" :guide="guide" />
  <RiskCheckCard v-else-if="risk" :risk="risk" />
  <NutritionResultCard v-else-if="nutrition" :nutrition="nutrition" :message-id="messageId" />
</template>