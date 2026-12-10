import json
import sys

def apply_diff(content, chunks):
    lines = content.split('\n')
    # chunks must be sorted by StartLine descending so we don't mess up indices
    chunks = sorted(chunks, key=lambda c: c['StartLine'], reverse=True)
    for chunk in chunks:
        start = chunk['StartLine'] - 1
        end = chunk['EndLine']
        # replace the lines from start to end with replacement content
        lines[start:end] = chunk['ReplacementContent'].split('\n')
    return '\n'.join(lines)

log_file = r'C:\Users\erwin\.gemini\antigravity-ide\brain\e35dbb3b-4c5b-4f5a-8e29-0ee5784b10e9\.system_generated\logs\transcript.jsonl'
file_content = ""
with open(log_file, 'r', encoding='utf-8') as f:
    for line in f:
        data = json.loads(line)
        if 'tool_calls' in data:
            for tc in data['tool_calls']:
                name = tc.get('name')
                args = tc.get('args', {})
                if name == 'write_to_file' and 'builder.go' in args.get('TargetFile', ''):
                    file_content = args.get('CodeContent', '')
                elif name == 'multi_replace_file_content' and 'builder.go' in args.get('TargetFile', ''):
                    chunks = args.get('ReplacementChunks', [])
                    if isinstance(chunks, str):
                        chunks = json.loads(chunks)
                    file_content = apply_diff(file_content, chunks)

with open(r'k:\Scrape Artikel\pkg\imagegen\builder.go', 'w', encoding='utf-8') as out:
    out.write(file_content)
print("Extracted successfully!")
