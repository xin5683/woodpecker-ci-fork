export type RegistryType = 'static' | 'aws_ecr' | 'gcp_artifact_registry' | 'azure_acr';

export interface RegistryProviderConfig {
  auth?: string;
  region?: string;
  access_key_id?: string;
  role_arn?: string;
  tenant_id?: string;
  client_id?: string;
}

export interface Registry {
  id: string;
  repo_id: number;
  org_id: number;
  address: string;
  username: string;
  password: string;
  type?: RegistryType;
  provider_config?: RegistryProviderConfig;
  readonly: boolean;
  created_at: number;
  updated_at: number;
}

export interface RegistryWithOrg extends Registry {
  org_name: string;
  scope_type: 'user' | 'org' | 'global';
  forge_id?: number;
  forge_name?: string;
  forge_icon?: string;
  forge_type?: string;
}
