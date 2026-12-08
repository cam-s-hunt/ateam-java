<script lang="ts">
	let { start }: { start: number } = $props();
	let count = $state(start);
</script>

<p>Count: {count}</p>
<button type="button" onclick={() => (count += 1)}>Add one</button>
