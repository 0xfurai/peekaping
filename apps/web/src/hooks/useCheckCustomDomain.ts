import { getStatusPagesDomainByDomainOptions, getStatusPagesSlugBySlugQueryKey } from "@/api/@tanstack/react-query.gen";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { isStatusPageUnavailable } from "@/lib/admin-workspaces";
import { lockedStatusPage } from "@/lib/status-page-lock";

export const useCheckCustomDomain = (domain: string) => {
  const queryClient = useQueryClient();

  const { data: customDomain, isFetched, error } = useQuery({
    ...getStatusPagesDomainByDomainOptions({
      path: {
        domain,
      },
    }),
    refetchOnWindowFocus: false,
  });

  useEffect(() => {
    if (customDomain?.data?.slug) {
      queryClient.setQueryData(
        getStatusPagesSlugBySlugQueryKey({
          path: {
            slug: customDomain.data.slug,
          },
        }),
        customDomain
      );
    }
  }, [customDomain, queryClient]);

  return {
    // The slug of the domain's status page. One with a password tells its slug alone, and the page at
    // that slug asks for the password.
    slug: customDomain?.data?.slug || lockedStatusPage(error),
    isFetched,
    // The domain is a status page's whose workspace is suspended
    unavailable: isStatusPageUnavailable(error),
  };
};
