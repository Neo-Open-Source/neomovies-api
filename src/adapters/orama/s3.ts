import { AwsClient } from 'aws4fetch';
import type { SnapshotStore } from './engine';

export type S3SnapshotOptions = {
  endpoint: string;
  bucket: string;
  accessKeyId: string;
  secretAccessKey: string;
};

export function s3Snapshot(options: S3SnapshotOptions): SnapshotStore {
  const client = new AwsClient({
    accessKeyId: options.accessKeyId,
    secretAccessKey: options.secretAccessKey,
    service: 's3',
    region: 'auto',
  });
  const base = `${options.endpoint.replace(/\/+$/, '')}/${options.bucket}`;
  const url = (key: string): string =>
    `${base}/${key.split('/').map(encodeURIComponent).join('/')}`;

  return {
    async get(key) {
      const response = await client.fetch(url(key));
      if (response.status === 404) return null;
      if (!response.ok) throw new Error(`snapshot get failed: ${response.status}`);
      const body = await response.text();
      return { text: async () => body };
    },

    async put(key, value, options) {
      const headers: Record<string, string> = {
        'content-type': options?.httpMetadata?.contentType ?? 'application/octet-stream',
      };
      for (const [name, meta] of Object.entries(options?.customMetadata ?? {})) {
        headers[`x-amz-meta-${name.toLowerCase()}`] = meta;
      }
      const response = await client.fetch(url(key), { method: 'PUT', body: value, headers });
      if (!response.ok) throw new Error(`snapshot put failed: ${response.status}`);
    },
  };
}
