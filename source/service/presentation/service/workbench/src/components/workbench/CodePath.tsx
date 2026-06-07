type CodePathProps = {
  path: string;
};

export function CodePath({ path }: CodePathProps) {
  return (
    <code className="rounded-md bg-mint-100 px-1.5 py-0.5 font-mono text-xs text-ink-secondary">
      {path}
    </code>
  );
}
