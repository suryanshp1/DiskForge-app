<script lang="ts">
  interface Props {
    size?: number;
    class?: string;
  }
  let { size = 18, class: className = '' }: Props = $props();
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  aria-hidden="true"
  class={className}
>
  <!-- Brushed titanium main platter arc (260 deg) -->
  <path
    d="M10.48 3.65A8.5 8.5 0 1 0 20.47 12.74L16.72 12.41A4.75 4.75 0 1 1 11.15 7.34Z"
    fill="currentColor"
    fill-opacity="0.72"
  />
  <!-- Forged Signal-Mint sector wedge, slightly offset radially -->
  <path
    d="M13.68 2.48A8.5 8.5 0 0 1 21.85 10.65L18.14 10.98A4.8 4.8 0 0 0 13.35 6.19Z"
    fill="var(--accent-primary, #34d399)"
  />
  <!-- Precision spindle hub -->
  <circle cx="12" cy="12" r="2.2" fill="var(--accent-primary, #34d399)" />
</svg>
