<!--
  Icon: Tare's glyph set (Lucide, ISC), drawn with stroke 1.75, round caps and currentColor. The
  platform's Glyph keeps a closed set that lacks Tare's place icons (scale, ruler, drafting compass...), so Tare keeps
  its own map here; use Glyph for the names it has when inside platform components.
  Decorative unless label is given. Props: name, size (default 16), label, class.
-->
<script lang="ts" module>
  import Scale from '@lucide/svelte/icons/scale';
  import Wallet from '@lucide/svelte/icons/wallet';
  import Ruler from '@lucide/svelte/icons/ruler';
  import ShieldCheck from '@lucide/svelte/icons/shield-check';
  import DraftingCompass from '@lucide/svelte/icons/drafting-compass';
  import ChartLine from '@lucide/svelte/icons/chart-line';
  import Database from '@lucide/svelte/icons/database';
  import Lock from '@lucide/svelte/icons/lock';
  import Ellipsis from '@lucide/svelte/icons/ellipsis';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down';
  import Search from '@lucide/svelte/icons/search';
  import CircleUser from '@lucide/svelte/icons/circle-user';
  import Menu from '@lucide/svelte/icons/menu';
  import Moon from '@lucide/svelte/icons/moon';
  import Sun from '@lucide/svelte/icons/sun';
  import Bell from '@lucide/svelte/icons/bell';
  import Box from '@lucide/svelte/icons/box';
  import Plus from '@lucide/svelte/icons/plus';
  import OctagonX from '@lucide/svelte/icons/octagon-x';
  import Play from '@lucide/svelte/icons/play';
  import Lightbulb from '@lucide/svelte/icons/lightbulb';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import X from '@lucide/svelte/icons/x';
  import Check from '@lucide/svelte/icons/check';
  import ArrowRight from '@lucide/svelte/icons/arrow-right';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import Clock from '@lucide/svelte/icons/clock';
  import Minus from '@lucide/svelte/icons/minus';
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
  import ZoomIn from '@lucide/svelte/icons/zoom-in';
  import ZoomOut from '@lucide/svelte/icons/zoom-out';
  import Maximize2 from '@lucide/svelte/icons/maximize-2';
  import Eye from '@lucide/svelte/icons/eye';
  import Coins from '@lucide/svelte/icons/coins';
  import GitCompare from '@lucide/svelte/icons/git-compare';
  import ListOrdered from '@lucide/svelte/icons/list-ordered';
  import Footprints from '@lucide/svelte/icons/footprints';
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal';
  import Weight from '@lucide/svelte/icons/weight';
  import SquareDashed from '@lucide/svelte/icons/square-dashed';
  import LogOut from '@lucide/svelte/icons/log-out';
  import Link from '@lucide/svelte/icons/link';
  import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import Info from '@lucide/svelte/icons/info';
  import Pause from '@lucide/svelte/icons/pause';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import TrendingUp from '@lucide/svelte/icons/trending-up';
  import TrendingDown from '@lucide/svelte/icons/trending-down';
  import Download from '@lucide/svelte/icons/download';
  import Scissors from '@lucide/svelte/icons/scissors';
  import ArrowLeft from '@lucide/svelte/icons/arrow-left';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import Flag from '@lucide/svelte/icons/flag';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import Calendar from '@lucide/svelte/icons/calendar';
  import Expand from '@lucide/svelte/icons/expand';
  import Shrink from '@lucide/svelte/icons/shrink';
  import Layers from '@lucide/svelte/icons/layers';
  import EyeOff from '@lucide/svelte/icons/eye-off';

  export const icons = {
    'scale': Scale,
    'wallet': Wallet,
    'ruler': Ruler,
    'shield-check': ShieldCheck,
    'drafting-compass': DraftingCompass,
    'chart-line': ChartLine,
    'database': Database,
    'lock': Lock,
    'ellipsis': Ellipsis,
    'chevron-down': ChevronDown,
    'chevrons-up-down': ChevronsUpDown,
    'search': Search,
    'circle-user': CircleUser,
    'menu': Menu,
    'moon': Moon,
    'sun': Sun,
    'bell': Bell,
    'box': Box,
    'plus': Plus,
    'octagon-x': OctagonX,
    'play': Play,
    'lightbulb': Lightbulb,
    'chevron-right': ChevronRight,
    'chevron-left': ChevronLeft,
    'x': X,
    'check': Check,
    'arrow-right': ArrowRight,
    'triangle-alert': TriangleAlert,
    'clock': Clock,
    'minus': Minus,
    'rotate-ccw': RotateCcw,
    'zoom-in': ZoomIn,
    'zoom-out': ZoomOut,
    'maximize-2': Maximize2,
    'eye': Eye,
    'coins': Coins,
    'git-compare': GitCompare,
    'list-ordered': ListOrdered,
    'footprints': Footprints,
    'sliders-horizontal': SlidersHorizontal,
    'weight': Weight,
    'square-dashed': SquareDashed,
    'log-out': LogOut,
    'link': Link,
    'arrow-up-right': ArrowUpRight,
    'circle-alert': CircleAlert,
    'info': Info,
    'pause': Pause,
    'loader-circle': LoaderCircle,
    'trending-up': TrendingUp,
    'trending-down': TrendingDown,
    'download': Download,
    'scissors': Scissors,
    'arrow-left': ArrowLeft,
    'refresh-cw': RefreshCw,
    'flag': Flag,
    'circle-check': CircleCheck,
    calendar: Calendar,
    'expand': Expand,
    'shrink': Shrink,
    'layers': Layers,
    'eye-off': EyeOff
  } as const;
  export type IconName = keyof typeof icons;
</script>

<script lang="ts">
  let { name, size = 16, label, class: className = '' }: { name: IconName; size?: number; label?: string; class?: string } = $props();
  const C = $derived(icons[name]);
</script>

<C {size} strokeWidth={1.75} class="ic {className}" aria-label={label} aria-hidden={label ? undefined : 'true'} role={label ? 'img' : undefined} focusable="false" />
